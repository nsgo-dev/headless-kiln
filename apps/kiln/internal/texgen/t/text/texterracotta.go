package text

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
	ttrctDefaultSize   = 512
	ttrctMinSize       = 16
	ttrctMaxSize       = 4096
	ttrctDefaultRepeat = 4
	ttrctMinRepeat     = 1
	ttrctMaxRepeat     = 32
	ttrctDefaultStyle  = "saltillo"
	ttrctDefaultTint   = "terracotta"
	ttrctDefaultWear   = 0.35
	ttrctDefaultSeed   = int64(42)
)

var ttrctStyles = []string{"saltillo", "octagon", "hex"}

var ttrctNamedTints = map[string]ttrctRGB{
	"terracotta": {0.753, 0.369, 0.227},
	"ochre":      {0.788, 0.533, 0.259},
	"sienna":     {0.620, 0.278, 0.169},
	"tuscan":     {0.722, 0.420, 0.263},
	"adobe":      {0.702, 0.482, 0.345},
	"rose":       {0.737, 0.427, 0.376},
}

var ttrctNamedTintOrder = []string{"terracotta", "ochre", "sienna", "tuscan", "adobe", "rose"}

var TexterracottaCommand = &clikit.Command{
	Name:    "texterracotta",
	Summary: "Synthesize seamless procedural Mediterranean terracotta clay floor tiles, octagon-dot pavers, and hexagonal kiln-baked cotto PBR textures",
	Define:  ttrctDefine,
}

type ttrctResult struct {
	clikit.Result
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Style            string  `json:"style"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type ttrctOptions struct {
	Width     int
	Height    int
	Repeat    int
	Style     string
	Tint      string
	TintColor ttrctRGB
	Wear      float64
	Seed      int64
}

type ttrctMaps struct {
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

type ttrctRGB struct {
	r, g, b float64
}

type ttrctOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type ttrctCellSample struct {
	tileMask   float64 // 0 in mortar/grout, 1 on clay/ceramic face
	bevel      float64 // 0..1 elevation profile across tile bevel and crown
	edgeDist   float64 // normalized distance inward from nearest grout edge
	cornerProx float64 // 0..1 proximity to tile corner (1 at corner)
	localU     float64 // -0.5..0.5 local X inside tile
	localV     float64 // -0.5..0.5 local Y inside tile
	tileID     uint64  // deterministic periodic tile identifier
	isCabochon bool    // true for glazed diamond inlay in octagon style
}

func ttrctDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for 5-map PBR PNG output, the directory or .png file prefix with mexican-saltillo, tomette and quarry (required)")
	fs.StringVar(&style, "style", ttrctDefaultStyle, "terracotta tile `style` ("+strings.Join(ttrctStyles, ", ")+"), or mexican-saltillo (Mexican Saltillo pavers), tomette (Provençal hexagonal tomettes) or quarry (weathered courtyard quarry tiles)")
	size := clikit.SizeVar(fs, ttrctDefaultSize, ttrctMinSize, ttrctMaxSize)
	fs.Lookup("size").Usage = fmt.Sprintf("output size `N|WxH` in pixels, each side %d..%d (%d..%d with mexican-saltillo, tomette and quarry)", ttrctMinSize, ttrctMaxSize, ttrctxMinSize, ttrctxMaxSize)
	fs.IntVar(&repeat, "repeat", ttrctDefaultRepeat, fmt.Sprintf("tile pattern `repeats` per axis (%d..%d)", ttrctMinRepeat, ttrctMaxRepeat))
	fs.StringVar(&tint, "tint", ttrctDefaultTint, "clay base `tint` ("+strings.Join(ttrctNamedTintOrder, ", ")+" or #RRGGBB; with mexican-saltillo, tomette and quarry only #RRGGBB, unset by default)")
	fs.Float64Var(&wear, "wear", ttrctDefaultWear, "surface `wear`, efflorescence, and chipped edge patina (0..1; the style's own default with mexican-saltillo, tomette and quarry)")
	fs.Int64Var(&seed, "seed", ttrctDefaultSeed, fmt.Sprintf("deterministic integer `seed` for kiln firing variation and clay pores (%d by default with mexican-saltillo, tomette and quarry)", ttrctxDefaultSeed))
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex terracotta takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex terracotta requires -o <prefix>")
		}
		if key := strings.ToLower(strings.TrimSpace(style)); ttrctTileStyles[key] != "" {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			return ttrctxRun(a, set, outPrefix, key, size, repeat, tint, wear, seed, asJSON)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !ttrctIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, %s, got %q", strings.Join(ttrctStyles, ", "), strings.Join(ttrctTileNames, ", "), style)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < ttrctMinRepeat || repeat > ttrctMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", ttrctMinRepeat, ttrctMaxRepeat, repeat)
		}

		tintNorm, tintRGB, err := ttrctResolveTint(tint)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}

		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := ttrctOptions{
			Width:     size.W,
			Height:    size.H,
			Repeat:    repeat,
			Style:     style,
			Tint:      tintNorm,
			TintColor: tintRGB,
			Wear:      wear,
			Seed:      seed,
		}

		maps := ttrctSynthesize(opts)
		paths := ttrctResolvePaths(outPrefix)

		toWrite := []struct {
			path string
			img  image.Image
		}{
			{paths.albedo, maps.Albedo},
			{paths.normal, maps.Normal},
			{paths.roughness, maps.Roughness},
			{paths.ao, maps.AO},
			{paths.height, maps.Height},
		}
		for _, item := range toWrite {
			if err := ttrctWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := ttrctResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texterracotta"},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Style:            opts.Style,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    ttrctRound4(maps.MeanLuminance),
			MeanRoughness:    ttrctRound4(maps.MeanRoughness),
			MeanAO:           ttrctRound4(maps.MeanAO),
			SeamlessEdgeDiff: ttrctRound4(maps.SeamlessEdgeDiff),
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Tint, opts.Wear, opts.Seed,
				doc.MeanLuminance, doc.MeanRoughness, doc.MeanAO, doc.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func ttrctResolvePaths(outPrefix string) ttrctOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return ttrctOutputPaths{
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
	return ttrctOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func ttrctIsValidStyle(style string) bool {
	for _, s := range ttrctStyles {
		if style == s {
			return true
		}
	}
	return false
}

func ttrctResolveTint(raw string) (string, ttrctRGB, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if c, ok := ttrctNamedTints[s]; ok {
		return s, c, nil
	}
	if strings.HasPrefix(s, "#") && len(s) == 7 {
		v, err := strconv.ParseUint(s[1:], 16, 32)
		if err == nil {
			r := float64((v>>16)&0xff) / 255.0
			g := float64((v>>8)&0xff) / 255.0
			b := float64(v&0xff) / 255.0
			return s, ttrctRGB{r, g, b}, nil
		}
	}
	return "", ttrctRGB{}, fmt.Errorf("must be one of %s or #RRGGBB, got %q", strings.Join(ttrctNamedTintOrder, ", "), raw)
}

func ttrctSynthesize(opts ttrctOptions) ttrctMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	heights := make([]float64, total)
	albedoBuf := make([]ttrctRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	seedU := uint64(opts.Seed)
	rep := opts.Repeat
	wear := opts.Wear

	// Base clay palette derived from TintColor so custom tints shift hues naturally.
	baseClay := opts.TintColor
	warmClay := ttrctRGB{
		r: ttrctClamp01(baseClay.r*1.16 + 0.04),
		g: ttrctClamp01(baseClay.g*1.28 + 0.05),
		b: ttrctClamp01(baseClay.b*1.02 + 0.02),
	}
	scorchClay := ttrctRGB{
		r: ttrctClamp01(baseClay.r * 0.56),
		g: ttrctClamp01(baseClay.g * 0.50),
		b: ttrctClamp01(baseClay.b * 0.48),
	}
	rawBiscuit := ttrctRGB{
		r: ttrctClamp01(baseClay.r*1.12 + 0.14),
		g: ttrctClamp01(baseClay.g*1.18 + 0.14),
		b: ttrctClamp01(baseClay.b*1.12 + 0.12),
	}
	efflorescenceCol := ttrctRGB{0.86, 0.82, 0.75}

	// Style-specific grout and cabochon palettes.
	var groutCol, groutDarkCol ttrctRGB
	switch opts.Style {
	case "saltillo":
		groutCol = ttrctRGB{0.66, 0.59, 0.49}
		groutDarkCol = ttrctRGB{0.44, 0.38, 0.31}
	case "octagon":
		groutCol = ttrctRGB{0.69, 0.64, 0.56}
		groutDarkCol = ttrctRGB{0.46, 0.42, 0.36}
	default: // hex
		groutCol = ttrctRGB{0.76, 0.71, 0.63}
		groutDarkCol = ttrctRGB{0.50, 0.46, 0.39}
	}
	cabochonBase := ttrctRGB{0.15, 0.25, 0.34}
	cabochonGlaze := ttrctRGB{0.25, 0.40, 0.51}

	// Precompute hex row count (even integer for exact vertical periodicity).
	hexRows := 2 * int(math.Max(1, math.Round(float64(rep)/math.Sqrt(3))))

	// Periodic frequencies scale with repeat so texture density stays consistent.
	noiseFreqCoarse := rep * 2
	if noiseFreqCoarse < 4 {
		noiseFreqCoarse = 4
	}
	noiseFreqFine := rep * 8
	if noiseFreqFine < 16 {
		noiseFreqFine = 16
	}
	pitFreq := rep * 12
	if pitFreq < 24 {
		pitFreq = 24
	}

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			idx := y*w + x

			var sample ttrctCellSample
			switch opts.Style {
			case "saltillo":
				sample = ttrctEvalSaltillo(u, v, rep, seedU)
			case "octagon":
				sample = ttrctEvalOctagon(u, v, rep, seedU)
			default: // hex
				sample = ttrctEvalHex(u, v, rep, hexRows, seedU)
			}

			// Multi-scale strictly periodic noises.
			macroNoise := ttrctPeriodicFBM(u, v, noiseFreqCoarse, 3, seedU^0x13579)
			grainNoise := ttrctPeriodicFBM(u, v, noiseFreqFine, 3, seedU^0x2468a)
			sandNoise := ttrctPeriodicNoise(u, v, noiseFreqFine*2, seedU^0x9b7c5)
			wearNoise := ttrctPeriodicFBM(u, v, noiseFreqCoarse*2, 3, seedU^0x55aa3)
			pitDist := ttrctPeriodicWorley(u, v, pitFreq, seedU^0x77cc1)

			// Per-tile deterministic kiln firing attributes.
			tileTone := ttrctHash1(sample.tileID, seedU^0x31415)
			tileWarmth := ttrctHash1(sample.tileID, seedU^0x27182)
			tileFlashAngle := ttrctHash1(sample.tileID, seedU^0x16180) * 2 * math.Pi
			tileBow := (ttrctHash1(sample.tileID, seedU^0x14142) - 0.5) * 0.08
			tileRoughJitter := (ttrctHash1(sample.tileID, seedU^0x17320) - 0.5) * 0.08

			// Directional kiln-firing flash across each tile face.
			flashDir := sample.localU*math.Cos(tileFlashAngle) + sample.localV*math.Sin(tileFlashAngle)
			kilnFlash := ttrctClamp01(0.5 + flashDir*0.9 + (macroNoise-0.5)*0.45)

			// Grout appearance (sandy recessed mortar with depth shadow).
			groutHeight := 0.14 + 0.08*grainNoise + 0.04*(sandNoise-0.5)
			groutColor := ttrctLerpRGB(groutDarkCol, groutCol, ttrctClamp01(0.35+0.55*grainNoise+0.15*(sandNoise-0.5)))
			// Weathered dirt darkening inside mortar seams.
			groutColor = ttrctLerpRGB(groutColor, groutDarkCol, wear*0.35*(1.0-0.5*wearNoise))
			groutRough := ttrctClamp01(0.91 + 0.07*(sandNoise-0.5) + wear*0.03)

			// Evaluate tile body vs glazed cabochon inlay.
			var faceColor ttrctRGB
			var faceHeight, faceRough, faceCavity float64

			if sample.isCabochon {
				// Contrasting glazed ceramic diamond cabochon in octagon-dot layout.
				cabTone := ttrctHash1(sample.tileID, seedU^0x88ef1)
				glazeGrad := ttrctClamp01(0.35 + 0.45*sample.bevel + 0.20*(cabTone-0.5) + 0.12*(macroNoise-0.5))
				faceColor = ttrctLerpRGB(cabochonBase, cabochonGlaze, glazeGrad)

				// Subtle glaze crazing / wear scuffs on cabochon.
				scuff := ttrctSmoothstep(0.58, 0.85, wearNoise) * wear
				faceColor = ttrctLerpRGB(faceColor, rawBiscuit, scuff*0.22)

				// Slightly proud glazed pillow profile.
				faceHeight = 0.24 + 0.62*sample.bevel + 0.025*(grainNoise-0.5)
				// Smooth glazed ceramic with wear raising roughness on scuffs.
				faceRough = ttrctClamp01(0.20 + 0.08*(1.0-sample.bevel) + 0.06*(grainNoise-0.5) + wear*0.20*wearNoise)
				faceCavity = (1.0 - sample.bevel) * 0.45
			} else {
				// Kiln-fired terracotta clay body.
				clayCol := ttrctLerpRGB(baseClay, warmClay, ttrctClamp01(tileWarmth*0.65+kilnFlash*0.35))
				clayCol = ttrctLerpRGB(clayCol, scorchClay, ttrctClamp01((1.0-tileTone)*0.32+(1.0-kilnFlash)*0.22))

				// Style-specific kiln bands and clay texture.
				pitStrength := 0.25
				switch opts.Style {
				case "saltillo":
					// Warm ochre-orange clouding and hand-pressed surface ripples.
					cloud := ttrctSmoothstep(0.30, 0.78, macroNoise)
					clayCol = ttrctLerpRGB(clayCol, warmClay, cloud*0.24)
					pitStrength = 0.28
				case "octagon":
					// Refined Mediterranean floor paver with subtle mineral flecks.
					clayCol = ttrctLerpRGB(clayCol, scorchClay, (1.0-grainNoise)*0.12)
					pitStrength = 0.20
				case "hex":
					// Kiln-baked cotto firing scorch bands across the surface.
					scorchPhase := 2.0*math.Pi*float64(rep)*(u*0.7+v*0.7) + macroNoise*3.2
					scorchBand := 0.5 + 0.5*math.Sin(scorchPhase)
					scorchMask := ttrctSmoothstep(0.58, 0.92, scorchBand) * (0.45 + 0.55*tileTone)
					clayCol = ttrctLerpRGB(clayCol, scorchClay, scorchMask*0.42)
					pitStrength = 0.42
				}

				// Porous clay pinholes from periodic Worley minima.
				pitThreshold := 0.16 + 0.12*wear
				pitMask := (1.0 - ttrctSmoothstep(0.04, pitThreshold, pitDist)) * pitStrength * sample.tileMask
				clayCol = ttrctLerpRGB(clayCol, scorchClay, pitMask*0.55)

				// Chipped corner and edge wear exposing raw biscuit clay.
				chipTrigger := wearNoise*0.65 + grainNoise*0.35
				chipZone := sample.cornerProx*0.75 + (1.0-ttrctSmoothstep(0.0, 0.16, sample.edgeDist))*0.45
				chipMask := ttrctSmoothstep(0.52, 0.82, chipZone*(0.35+0.95*wear)*chipTrigger)
				clayCol = ttrctLerpRGB(clayCol, rawBiscuit, chipMask*0.62)

				// Mineral efflorescence (chalky pale bloom near grout edges).
				edgeBand := 1.0 - ttrctSmoothstep(0.02, 0.26, sample.edgeDist)
				effMask := ttrctSmoothstep(0.38, 0.80, wearNoise*0.7+macroNoise*0.3) * edgeBand * wear
				if opts.Style == "saltillo" {
					effMask *= 1.15
				}
				effMask = ttrctClamp01(effMask)
				clayCol = ttrctLerpRGB(clayCol, efflorescenceCol, effMask*0.48)

				// Foot-traffic crown burnishing (slightly warmer/lighter and smoother on tile centers).
				centerProx := ttrctSmoothstep(0.14, 0.45, sample.edgeDist)
				footBurnish := centerProx * wear * (0.45 + 0.55*macroNoise)
				clayCol = ttrctLerpRGB(clayCol, warmClay, footBurnish*0.14)

				// Fine mineral clay grit variation.
				clayCol = ttrctMulRGB(clayCol, 0.90+0.20*grainNoise)

				// Height: bevel + hand-pressed crown/bow + fine clay grain - pits - edge chips.
				crown := 0.26 + 0.60*sample.bevel + tileBow*sample.bevel
				if opts.Style == "saltillo" {
					// Extra hand-pressed organic pillow undulation.
					crown += (macroNoise - 0.5) * 0.08 * sample.bevel
				}
				faceHeight = crown + 0.045*(grainNoise-0.5) - pitMask*0.16 - chipMask*0.24

				// Roughness: porous matte clay (0.64..0.88), burnished lower on worn crowns, rougher in pits/chips/efflorescence.
				baseRough := 0.72
				switch opts.Style {
				case "saltillo":
					baseRough = 0.68
				case "octagon":
					baseRough = 0.70
				case "hex":
					baseRough = 0.78
				}
				faceRough = baseRough + tileRoughJitter + 0.10*(grainNoise-0.5) - footBurnish*0.14 + pitMask*0.14 + chipMask*0.12 + effMask*0.16
				faceRough = ttrctClamp01(faceRough)

				faceCavity = (1.0-sample.bevel)*0.55 + pitMask*0.55 + chipMask*0.32
				faceColor = clayCol
			}

			// Blend tile face and recessed mortar grout smoothly across the bevel mask.
			m := ttrctClamp01(sample.tileMask)
			hVal := ttrctClamp01(ttrctLerp(groutHeight, faceHeight, m))
			albedoVal := ttrctLerpRGB(groutColor, faceColor, m)
			roughVal := ttrctClamp01(ttrctLerp(groutRough, faceRough, m))
			cavityVal := ttrctClamp01(ttrctLerp(0.82, faceCavity, m))

			heights[idx] = hVal
			albedoBuf[idx] = albedoVal
			roughBuf[idx] = roughVal
			cavityBuf[idx] = cavityVal
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	aoImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	normalStrength := 3.0
	switch opts.Style {
	case "saltillo":
		normalStrength = 3.2
	case "octagon":
		normalStrength = 2.8
	case "hex":
		normalStrength = 3.4
	}
	// Each axis spans one tile, so its slope scales with its own side.
	gradScaleX := max(normalStrength*(float64(w)/512.0), 0.8)
	gradScaleY := max(normalStrength*(float64(h)/512.0), 0.8)

	var sumLuma, sumRough, sumAO float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

			// Strictly periodic Sobel gradient for seamless normal map.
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

			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: ttrctToByte(nx*0.5 + 0.5),
				G: ttrctToByte(ny*0.5 + 0.5),
				B: ttrctToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Periodic ambient occlusion combining grout/pit cavity and local height depression.
			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := ttrctClamp01((localMean - hC) * 2.6)
			ao := ttrctClamp01(1.0 - cavityBuf[idx]*0.54 - crevice*0.30)
			aoImg.SetGray(x, y, color.Gray{Y: ttrctToByte(ao)})
			sumAO += ao

			heightImg.SetGray(x, y, color.Gray{Y: ttrctToByte(hC)})

			rVal := ttrctClamp01(roughBuf[idx])
			roughImg.SetGray(x, y, color.Gray{Y: ttrctToByte(rVal)})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := ttrctClamp01(c.r)
			gC := ttrctClamp01(c.g)
			bC := ttrctClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: ttrctToByte(rC),
				G: ttrctToByte(gC),
				B: ttrctToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	invTotal := 1.0 / float64(total)
	return ttrctMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		SeamlessEdgeDiff: ttrctSeamlessEdgeDiff(albedoImg),
	}
}

// ttrctEvalSaltillo evaluates a hand-pressed square Saltillo courtyard tile with organic irregular pillowed edges and wide sandy grout.
func ttrctEvalSaltillo(u, v float64, rep int, seed uint64) ttrctCellSample {
	repF := float64(rep)
	// Gentle periodic edge wobble simulating hand-molded wet clay frames.
	warpFreq := rep * 2
	if warpFreq < 4 {
		warpFreq = 4
	}
	wu := (ttrctPeriodicFBM(u, v, warpFreq, 2, seed^0xa1b2c) - 0.5) * 0.036
	wv := (ttrctPeriodicFBM(u, v, warpFreq, 2, seed^0xd3e4f) - 0.5) * 0.036

	gx := (u + wu/repF) * repF
	gy := (v + wv/repF) * repF

	ix := ttrctModInt(int(math.Floor(gx)), rep)
	iy := ttrctModInt(int(math.Floor(gy)), rep)
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	cx := fx - 0.5
	cy := fy - 0.5

	// Rounded-box SDF (half-extent 0.425, corner radius 0.065) leaves wide sandy grout.
	const halfExtent = 0.425
	const cornerRad = 0.065
	qx := math.Abs(cx) - (halfExtent - cornerRad)
	qy := math.Abs(cy) - (halfExtent - cornerRad)
	sdf := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - cornerRad
	// Positive inside tile.
	inDist := -sdf

	tileMask := ttrctSmoothstep(-0.015, 0.025, inDist)
	// Pillowed hand-pressed crown: broad soft bevel rising to a gently domed face.
	bevelEdge := ttrctSmoothstep(0.0, 0.14, inDist)
	dome := 1.0 - 0.22*(cx*cx+cy*cy)*4.0
	bevel := ttrctClamp01(math.Pow(bevelEdge, 0.65) * ttrctClamp01(dome))

	// Corner proximity peaks where both |cx| and |cy| are near the tile boundary.
	cornerProx := ttrctSmoothstep(0.24, 0.42, math.Abs(cx)) * ttrctSmoothstep(0.24, 0.42, math.Abs(cy))

	return ttrctCellSample{
		tileMask:   tileMask,
		bevel:      bevel,
		edgeDist:   ttrctClamp01(inDist / halfExtent),
		cornerProx: cornerProx,
		localU:     cx,
		localV:     cy,
		tileID:     ttrctHashUint(uint64(ix), uint64(iy), 1),
	}
}

// ttrctEvalOctagon evaluates classic Mediterranean octagonal clay pavers inlaid with contrasting corner diamond glazed cabochons.
func ttrctEvalOctagon(u, v float64, rep int, seed uint64) ttrctCellSample {
	repF := float64(rep)
	// Subtle organic mortar wobble so edges feel hand-laid rather than sterile CAD.
	warpFreq := rep * 3
	if warpFreq < 4 {
		warpFreq = 4
	}
	wu := (ttrctPeriodicNoise(u, v, warpFreq, seed^0x4c11d) - 0.5) * 0.012
	wv := (ttrctPeriodicNoise(u, v, warpFreq, seed^0x8e22a) - 0.5) * 0.012

	gx := (u + wu/repF) * repF
	gy := (v + wv/repF) * repF

	ix := ttrctModInt(int(math.Floor(gx)), rep)
	iy := ttrctModInt(int(math.Floor(gy)), rep)
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	cx := fx - 0.5
	cy := fy - 0.5

	const groutHalf = 0.026
	// Regular octagon inscribed in unit square: both axis and diagonal apothems equal 0.5.
	dAxis := 0.5 - groutHalf - math.Max(math.Abs(cx), math.Abs(cy))
	dDiag := 0.5 - groutHalf - (math.Abs(cx)+math.Abs(cy))/math.Sqrt2
	octSDF := math.Min(dAxis, dDiag)

	// Corner diamond cabochon centered at nearest periodic grid vertex (0,0)/(1,0)/(0,1)/(1,1).
	dxCorner := math.Min(fx, 1.0-fx)
	dyCorner := math.Min(fy, 1.0-fy)
	const diamondApothem = 1.0/math.Sqrt2 - 0.5 // exact complement of inscribed regular octagon
	diaSDF := (diamondApothem - groutHalf) - (dxCorner+dyCorner)/math.Sqrt2

	if diaSDF > octSDF {
		// Inside or nearest to the corner diamond cabochon.
		cix := ttrctModInt(int(math.Round(gx)), rep)
		ciy := ttrctModInt(int(math.Round(gy)), rep)
		// Signed offset from nearest corner in [-0.5, 0.5].
		lu := fx
		if lu > 0.5 {
			lu -= 1.0
		}
		lv := fy
		if lv > 0.5 {
			lv -= 1.0
		}
		tileMask := ttrctSmoothstep(-0.010, 0.015, diaSDF)
		bevel := math.Pow(ttrctSmoothstep(0.0, 0.075, diaSDF), 0.70)
		return ttrctCellSample{
			tileMask:   tileMask,
			bevel:      ttrctClamp01(bevel),
			edgeDist:   ttrctClamp01(diaSDF / (diamondApothem - groutHalf)),
			cornerProx: 0,
			localU:     lu,
			localV:     lv,
			tileID:     ttrctHashUint(uint64(cix), uint64(ciy), 2),
			isCabochon: true,
		}
	}

	tileMask := ttrctSmoothstep(-0.012, 0.018, octSDF)
	bevel := math.Pow(ttrctSmoothstep(0.0, 0.085, octSDF), 0.72)
	// Corner proximity peaks where both axis and diagonal faces meet (octagon vertices).
	axisNear := 1.0 - ttrctSmoothstep(0.0, 0.12, dAxis)
	diagNear := 1.0 - ttrctSmoothstep(0.0, 0.12, dDiag)
	cornerProx := axisNear * diagNear

	return ttrctCellSample{
		tileMask:   tileMask,
		bevel:      ttrctClamp01(bevel),
		edgeDist:   ttrctClamp01(octSDF / (0.5 - groutHalf)),
		cornerProx: cornerProx,
		localU:     cx,
		localV:     cy,
		tileID:     ttrctHashUint(uint64(ix), uint64(iy), 3),
		isCabochon: false,
	}
}

// ttrctEvalHex evaluates rustic hexagonal kiln-baked cotto tiles on a strictly periodic even-row lattice.
func ttrctEvalHex(u, v float64, cols, rows int, seed uint64) ttrctCellSample {
	const sqrt3Half = 0.8660254037844386
	periodX := float64(cols)
	periodY := float64(rows) * sqrt3Half

	// Organic kiln edge irregularity (strictly periodic in U and V).
	warpFreq := cols * 2
	if warpFreq < 4 {
		warpFreq = 4
	}
	wu := (ttrctPeriodicFBM(u, v, warpFreq, 2, seed^0x5f375) - 0.5) * 0.022
	wv := (ttrctPeriodicFBM(u, v, warpFreq, 2, seed^0x9a4b2) - 0.5) * 0.022

	px := math.Mod((u+wu/periodX)*periodX+periodX, periodX)
	py := math.Mod((v+wv/periodY)*periodY+periodY, periodY)

	baseRow := int(math.Floor(py / sqrt3Half))
	baseCol := int(math.Floor(px))

	bestDist2 := math.MaxFloat64
	var bestDX, bestDY float64
	var bestCol, bestRow int

	// 3x3 periodic lattice search finds the exact nearest hex center.
	for dr := -1; dr <= 1; dr++ {
		r := ttrctModInt(baseRow+dr, rows)
		rowShift := 0.5 * float64(r&1)
		cy := float64(r) * sqrt3Half
		for dc := -1; dc <= 1; dc++ {
			c := ttrctModInt(baseCol+dc, cols)
			cx := float64(c) + rowShift

			dx := px - cx
			if dx > periodX*0.5 {
				dx -= periodX
			} else if dx < -periodX*0.5 {
				dx += periodX
			}
			dy := py - cy
			if dy > periodY*0.5 {
				dy -= periodY
			} else if dy < -periodY*0.5 {
				dy += periodY
			}

			d2 := dx*dx + dy*dy
			if d2 < bestDist2 {
				bestDist2 = d2
				bestDX = dx
				bestDY = dy
				bestCol = c
				bestRow = r
			}
		}
	}

	// Exact pointy-top regular hexagon distance along its 3 symmetric normal axes.
	a1 := math.Abs(bestDX)
	a2 := math.Abs(0.5*bestDX + sqrt3Half*bestDY)
	a3 := math.Abs(-0.5*bestDX + sqrt3Half*bestDY)

	// Sort a1, a2, a3 so maxA is the distance to the nearest face and midA is the second-nearest face (for corner detection).
	maxA, midA := a1, a2
	if midA > maxA {
		maxA, midA = midA, maxA
	}
	if a3 > maxA {
		midA = maxA
		maxA = a3
	} else if a3 > midA {
		midA = a3
	}

	const groutHalf = 0.032
	inDist := (0.5 - groutHalf) - maxA
	tileMask := ttrctSmoothstep(-0.014, 0.022, inDist)
	bevel := math.Pow(ttrctSmoothstep(0.0, 0.095, inDist), 0.72)

	// Corner proximity is high where both maxA and midA approach the hex boundary (0.5 - groutHalf).
	cornerProx := ttrctSmoothstep(0.32, 0.46, maxA) * ttrctSmoothstep(0.28, 0.45, midA)

	return ttrctCellSample{
		tileMask:   tileMask,
		bevel:      ttrctClamp01(bevel),
		edgeDist:   ttrctClamp01(inDist / (0.5 - groutHalf)),
		cornerProx: cornerProx,
		localU:     bestDX,
		localV:     bestDY,
		tileID:     ttrctHashUint(uint64(bestCol), uint64(bestRow), 4),
	}
}

func ttrctPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	amp := 0.5
	norm := 0.0
	sum := 0.0
	period := basePeriod
	for i := 0; i < octaves; i++ {
		sum += amp * ttrctPeriodicNoise(u, v, period, seed+uint64(i)*0x9e3779b9)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func ttrctPeriodicNoise(u, v float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	pf := float64(period)
	x := u * pf
	y := v * pf
	x0 := ttrctModInt(int(math.Floor(x)), period)
	y0 := ttrctModInt(int(math.Floor(y)), period)
	x1 := (x0 + 1) % period
	y1 := (y0 + 1) % period

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := ttrctHash2(uint64(x0), uint64(y0), seed)
	n10 := ttrctHash2(uint64(x1), uint64(y0), seed)
	n01 := ttrctHash2(uint64(x0), uint64(y1), seed)
	n11 := ttrctHash2(uint64(x1), uint64(y1), seed)

	nx0 := ttrctLerp(n00, n10, sx)
	nx1 := ttrctLerp(n01, n11, sx)
	return ttrctLerp(nx0, nx1, sy)
}

func ttrctPeriodicWorley(u, v float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	pf := float64(period)
	px := u * pf
	py := v * pf
	cx0 := ttrctModInt(int(math.Floor(px)), period)
	cy0 := ttrctModInt(int(math.Floor(py)), period)

	minD2 := 4.0
	for dy := -1; dy <= 1; dy++ {
		ny := ttrctModInt(cy0+dy, period)
		for dx := -1; dx <= 1; dx++ {
			nx := ttrctModInt(cx0+dx, period)
			jx := float64(cx0+dx) + ttrctHash2(uint64(nx), uint64(ny), seed^0x1111)
			jy := float64(cy0+dy) + ttrctHash2(uint64(nx), uint64(ny), seed^0x2222)
			ddx := px - jx
			ddy := py - jy
			d2 := ddx*ddx + ddy*ddy
			if d2 < minD2 {
				minD2 = d2
			}
		}
	}
	return ttrctClamp01(math.Sqrt(minD2))
}

func ttrctHashUint(a, b, tag uint64) uint64 {
	h := a*0x9e3779b97f4a7c15 ^ b*0x517cc1b727220a95 ^ tag*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	return h ^ (h >> 31)
}

func ttrctHash1(x, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(uint64(1)<<53)
}

func ttrctHash2(x, y, seed uint64) float64 {
	return ttrctHash1(x*0x9e3779b97f4a7c15^y*0x517cc1b727220a95, seed)
}

func ttrctModInt(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func ttrctSeamlessEdgeDiff(img *image.NRGBA) float64 {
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
		sum += ttrctRGBDiff(cL, cR)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += ttrctRGBDiff(cT, cB)
		count++
	}
	return sum / float64(count)
}

func ttrctRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func ttrctWritePNG(path string, img image.Image) error {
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
	encErr := png.Encode(f, img)
	closeErr := f.Close()
	if encErr != nil {
		return fmt.Errorf("encode png %s: %w", path, encErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", path, closeErr)
	}
	return nil
}

func ttrctLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func ttrctLerpRGB(a, b ttrctRGB, t float64) ttrctRGB {
	return ttrctRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func ttrctMulRGB(a ttrctRGB, s float64) ttrctRGB {
	return ttrctRGB{r: a.r * s, g: a.g * s, b: a.b * s}
}

func ttrctSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := ttrctClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func ttrctClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func ttrctToByte(v float64) uint8 {
	v = ttrctClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func ttrctRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
