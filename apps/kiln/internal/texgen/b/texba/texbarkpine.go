package texba

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"strconv"
	"strings"
)

const (
	tbrkpDefaultSize   = 512
	tbrkpMinSize       = 16
	tbrkpMaxSize       = 4096
	tbrkpDefaultStyle  = "ponderosa"
	tbrkpDefaultRepeat = 3
	tbrkpMinRepeat     = 1
	tbrkpMaxRepeat     = 16
	tbrkpDefaultWear   = 0.35
	tbrkpMinWear       = 0.0
	tbrkpMaxWear       = 1.0
	tbrkpDefaultSeed   = int64(1)
)

var tbrkpStyles = []string{"ponderosa", "redwood", "mossy"}

var TexbarkpineCommand = &clikit.Command{
	Name:    "texbarkpine",
	Summary: "Synthesize seamless procedural pine, giant redwood, mossy boreal spruce, flaking ponderosa, fibrous redwood and wildfire-charred conifer bark PBR texture maps",
	Define:  tbrkpDefine,
	Out:     clikit.OutMaps,
}

type tbrkpOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tbrkpReport struct {
	OutDir           string  `json:"outDir"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	ContrastStdDev   float64 `json:"contrastStdDev"`
	MeanHeight       float64 `json:"meanHeight"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tbrkpResult struct {
	clikit.Result
	tbrkpReport
}

type tbrkpRGB struct {
	r, g, b float64
}

type tbrkpSample struct {
	albedo    tbrkpRGB
	height    float64
	roughness float64
	aoBias    float64
}

type tbrkpMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    tbrkpReport
}

type tbrkpVoronoiSample struct {
	f1   float64
	f2   float64
	edge float64
	id   float64
	id2  float64
}

func tbrkpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", clikit.PBRMapsUsage)
	fs.StringVar(&styleStr, "style", tbrkpDefaultStyle, "conifer bark `style` ("+strings.Join(tbrkpStyles, ", ")+")")
	size := clikit.SizeVar(fs, tbrkpDefaultSize, tbrkpMinSize, tbrkpMaxSize)
	fs.IntVar(&repeat, "repeat", tbrkpDefaultRepeat, fmt.Sprintf("pattern tiling `repeats` across tile (%d..%d)", tbrkpMinRepeat, tbrkpMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional base bark `#RRGGBB` hex color tint override")
	fs.Float64Var(&wear, "wear", tbrkpDefaultWear, fmt.Sprintf("bark flaking, weathering, or moss `intensity` (%g..%g)", tbrkpMinWear, tbrkpMaxWear))
	fs.Int64Var(&seed, "seed", tbrkpDefaultSeed, "deterministic integer `seed` for bark plates, grain, and weathering")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", tpnbkVariant)

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex barkpine takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex barkpine requires -o <folder or albedo.png>")
		}

		style, err := tbrkpParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(tbrkpStyles, tpnbkVariant), ", "), styleStr)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tbrkpCheckIntRange("repeat", repeat, tbrkpMinRepeat, tbrkpMaxRepeat); err != nil {
			return err
		}
		if err := tbrkpCheckFloatRange("wear", wear, tbrkpMinWear, tbrkpMaxWear); err != nil {
			return err
		}
		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tbrkpParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tbrkpOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tbrkpGenerateDir(opts)
		if err != nil {
			return err
		}

		doc := tbrkpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texbarkpine"},
			tbrkpReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbrkpParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case "ponderosa", "redwood", "mossy":
		return v, nil
	default:
		return "", fmt.Errorf("expected ponderosa, redwood, or mossy, got %q", s)
	}
}

func tbrkpCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tbrkpCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tbrkpParseHexColor(s string) (tbrkpRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tbrkpRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tbrkpRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tbrkpRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tbrkpGenerateDir(opts tbrkpOptions) (tbrkpReport, error) {
	maps, err := tbrkpSynthesize(opts)
	if err != nil {
		return tbrkpReport{}, err
	}

	if err := os.MkdirAll(clikit.MapDir(opts.OutDir), 0o755); err != nil {
		return tbrkpReport{}, fmt.Errorf("create output directory %s: %w", clikit.MapDir(opts.OutDir), err)
	}

	albedoPath := clikit.MapPath(opts.OutDir, "albedo")
	normalPath := clikit.MapPath(opts.OutDir, "normal")
	roughPath := clikit.MapPath(opts.OutDir, "roughness")
	aoPath := clikit.MapPath(opts.OutDir, "ao")
	heightPath := clikit.MapPath(opts.OutDir, "height")

	outputs := []struct {
		path string
		img  *image.NRGBA
	}{
		{albedoPath, maps.albedo},
		{normalPath, maps.normal},
		{roughPath, maps.roughness},
		{aoPath, maps.ao},
		{heightPath, maps.height},
	}
	for _, o := range outputs {
		if err := tbrkpWritePNG(o.path, o.img); err != nil {
			return tbrkpReport{}, err
		}
	}

	rep := maps.report
	rep.OutDir = clikit.MapDir(opts.OutDir)
	rep.Albedo = albedoPath
	rep.Normal = normalPath
	rep.Roughness = roughPath
	rep.AO = aoPath
	rep.Height = heightPath
	return rep, nil
}

func tbrkpWritePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return fmt.Errorf("encode png %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func tbrkpSynthesize(opts tbrkpOptions) (*tbrkpMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	hasTint := false
	var tintColor tbrkpRGB
	if opts.Tint != "" {
		c, err := tbrkpParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintColor = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0x6A09E667F3BCC909

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	var (
		sumLuma   float64
		sumLumaSq float64
		sumHeight float64
		sumRough  float64
	)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	for y := 0; y < h; y++ {
		v := float64(y) * invH
		for x := 0; x < w; x++ {
			u := float64(x) * invW
			idx := y*w + x

			var s tbrkpSample
			switch opts.Style {
			case "ponderosa":
				s = tbrkpEvalPonderosa(u, v, opts.Repeat, opts.Wear, hasTint, tintColor, seedBase)
			case "redwood":
				s = tbrkpEvalRedwood(u, v, opts.Repeat, opts.Wear, hasTint, tintColor, seedBase)
			case "mossy":
				s = tbrkpEvalMossy(u, v, opts.Repeat, opts.Wear, hasTint, tintColor, seedBase)
			default:
				return nil, fmt.Errorf("unsupported style %q", opts.Style)
			}

			s.height = tbrkpClamp(s.height, 0, 1)
			s.roughness = tbrkpClamp(s.roughness, 0.05, 1)
			s.aoBias = tbrkpClamp(s.aoBias, 0.1, 1)

			heightBuf[idx] = s.height
			roughBuf[idx] = s.roughness
			aoBiasBuf[idx] = s.aoBias

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tbrkpToByte(s.albedo.r),
				G: tbrkpToByte(s.albedo.g),
				B: tbrkpToByte(s.albedo.b),
				A: 255,
			})

			luma := tbrkpLuma(s.albedo)
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += s.height
			sumRough += s.roughness
		}
	}

	normalStrength := 6.5
	if opts.Style == "redwood" {
		normalStrength = 7.5
	} else if opts.Style == "mossy" {
		normalStrength = 5.5
	}

	normalImg := tbrkpBuildNormalMap(heightBuf, w, h, normalStrength)
	aoImg, meanAO := tbrkpBuildAOMap(heightBuf, aoBiasBuf, w, h)
	roughImg := tbrkpBuildGrayImage(roughBuf, w, h)
	heightImg := tbrkpBuildGrayImage(heightBuf, w, h)

	fTotal := float64(total)
	meanLuma := sumLuma / fTotal
	variance := math.Max(0, sumLumaSq/fTotal-meanLuma*meanLuma)
	seamDiff := tbrkpSeamlessDiff(heightBuf, w, h)

	rep := tbrkpReport{
		Resolution:       [2]int{w, h},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    meanLuma,
		ContrastStdDev:   math.Sqrt(variance),
		MeanHeight:       sumHeight / fTotal,
		MeanRoughness:    sumRough / fTotal,
		MeanAO:           meanAO,
		SeamlessEdgeDiff: seamDiff,
	}
	if w == h {
		rep.Size = w
	}

	return &tbrkpMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    rep,
	}, nil
}

// tbrkpEvalPonderosa synthesizes scaly Scots/ponderosa pine bark: warm cinnamon-orange
// and grey-brown interlocking puzzle-piece plates separated by deep dark vertical fissures
// with flaky layered plate edges.
func tbrkpEvalPonderosa(u, v float64, repeat int, wear float64, hasTint bool, tint tbrkpRGB, seed uint64) tbrkpSample {
	fx := repeat * 2
	fy := repeat

	// Periodic domain warp for organic puzzle-piece plate contours.
	warpU := (tbrkpTileFBM(u, v, repeat*2, repeat*2, 3, seed^0x11) - 0.5) * 0.085
	warpV := (tbrkpTileFBM(u, v, repeat*2, repeat, 3, seed^0x22) - 0.5) * 0.11
	wu := u + warpU
	wv := v + warpV

	// Primary large interlocking bark plates (vertically elongated).
	plate := tbrkpTileVoronoi(wu, wv, fx, fy, seed^0x33)
	// Secondary finer sub-plates for puzzle-piece subdivision inside larger plates.
	subPlate := tbrkpTileVoronoi(wu+0.03*warpV, wv-0.02*warpU, fx*2, fy*2, seed^0x44)

	// Deep vertical fissure mask along plate borders.
	fissureWidth := 0.095 + 0.055*wear
	primaryMask := tbrkpSmoothstep(0.015, fissureWidth, plate.edge)
	subFissure := tbrkpSmoothstep(0.01, 0.065+0.03*wear, subPlate.edge)

	// Emphasize continuous vertical main fissures using vertically stretched ridged noise.
	vertCrack := tbrkpTileRidgedFBM(u+warpU*0.6, v, repeat*3, repeat, 3, seed^0x55)
	vertGroove := tbrkpSmoothstep(0.58, 0.90, vertCrack)
	plateMask := primaryMask * (0.72 + 0.28*subFissure) * (1.0 - 0.45*vertGroove)
	plateMask = tbrkpClamp(plateMask, 0, 1)

	// Flaky layered terraced edges around plate margins.
	edgeBand := tbrkpSmoothstep(0.02, 0.22, plate.edge) * (1.0 - tbrkpSmoothstep(0.22, 0.42, plate.edge))
	flakeNoise := tbrkpTileFBM(u, v, repeat*8, repeat*4, 4, seed^0x66)
	layerCoord := plate.edge*9.0 + flakeNoise*1.6
	layerStep := math.Floor(layerCoord) + tbrkpSmoothstep(0.15, 0.85, layerCoord-math.Floor(layerCoord))
	flakeTerrace := tbrkpClamp(layerStep/4.5, 0, 1)

	// Vertical flaky bark micro-grain on plate faces.
	grain := tbrkpTileFBM(u, v, repeat*14, repeat*4, 4, seed^0x77)
	micro := tbrkpTileFBM(u, v, repeat*24, repeat*12, 3, seed^0x88)

	// Per-plate elevation and color variation.
	plateElev := 0.72 + 0.28*plate.id
	h := 0.08 + plateMask*plateElev*(0.52+0.26*flakeTerrace)
	h += plateMask * (grain - 0.5) * 0.11
	h += plateMask * (micro - 0.5) * 0.04
	h -= (1.0 - plateMask) * (0.06 * vertGroove)

	// Color palette: cinnamon-orange inner flakes, warm ochre-brown plates, weathered grey-brown tops, dark charcoal fissures.
	cinnamon := tbrkpRGB{0.62, 0.31, 0.15}
	warmBrown := tbrkpRGB{0.44, 0.26, 0.17}
	greyBrown := tbrkpRGB{0.34, 0.29, 0.25}
	fissureCol := tbrkpRGB{0.08, 0.05, 0.04}

	if hasTint {
		cinnamon = tbrkpTintRGB(cinnamon, tint, 0.55)
		warmBrown = tbrkpTintRGB(warmBrown, tint, 0.65)
		greyBrown = tbrkpTintRGB(greyBrown, tint, 0.50)
	}

	// Mix plate face between cinnamon, warm brown, and weathered grey-brown based on plate ID and wear.
	plateCol := tbrkpLerpRGB(warmBrown, cinnamon, tbrkpClamp(0.25+0.65*plate.id, 0, 1))
	weatherAmt := tbrkpClamp(wear*0.75+(plate.id2-0.5)*0.28+(grain-0.5)*0.22, 0, 1)
	plateCol = tbrkpLerpRGB(plateCol, greyBrown, weatherAmt*0.65)

	// Freshly exposed cinnamon-orange flaking along stepped plate edges.
	freshFlake := edgeBand * tbrkpSmoothstep(0.35, 0.80, flakeNoise) * (0.45 + 0.55*wear)
	plateCol = tbrkpLerpRGB(plateCol, tbrkpScaleRGB(cinnamon, 1.12), freshFlake*0.72)

	// Subtle horizontal/diagonal flake highlights and grain darkening.
	plateCol = tbrkpScaleRGB(plateCol, 0.86+0.26*grain+0.08*(micro-0.5))

	// Blend into deep dark vertical fissures.
	col := tbrkpLerpRGB(fissureCol, plateCol, tbrkpSmoothstep(0.05, 0.72, plateMask))

	// Roughness: matte flaky plates (~0.76..0.88), very rough deep fissures (~0.95).
	rough := tbrkpLerp(0.96, 0.74+0.12*weatherAmt+0.06*(1.0-grain), plateMask)
	rough += freshFlake * 0.05

	// AO bias: strong shadowing inside deep fissures and under flaky overhangs.
	aoBias := tbrkpLerp(0.22, 0.96, tbrkpSmoothstep(0.02, 0.68, plateMask))
	aoBias -= edgeBand * 0.12 * (1.0 - flakeTerrace)

	return tbrkpSample{
		albedo:    col,
		height:    h,
		roughness: rough,
		aoBias:    aoBias,
	}
}

// tbrkpEvalRedwood synthesizes thick fibrous reddish-mahogany giant conifer bark with
// long continuous vertical braided ridges, stringy fibrous micro-grain, and deep shadowed grooves.
func tbrkpEvalRedwood(u, v float64, repeat int, wear float64, hasTint bool, tint tbrkpRGB, seed uint64) tbrkpSample {
	ridgeFreq := repeat * 3

	// Gentle vertical meander so ridges continuously braid and interweave seamlessly.
	braidWarp1 := (tbrkpTileFBM(u, v, repeat*2, repeat, 3, seed^0x101) - 0.5) * 0.16
	braidWarp2 := (tbrkpTileFBM(u+0.37, v+0.19, repeat*2, repeat, 3, seed^0x202) - 0.5) * 0.16

	// Two overlapping braided ridge systems at complementary phases.
	phase1 := (u+braidWarp1)*float64(ridgeFreq)*2.0*math.Pi + math.Sin(v*float64(repeat)*2.0*math.Pi)*0.55
	phase2 := (u+braidWarp2)*float64(ridgeFreq+repeat)*2.0*math.Pi - math.Cos(v*float64(repeat)*2.0*math.Pi)*0.65

	// Rounded thick ridge crowns with deep V-shaped grooves.
	r1 := 0.5 + 0.5*math.Cos(phase1)
	r1 = math.Pow(r1, 0.62)
	r2 := 0.5 + 0.5*math.Cos(phase2)
	r2 = math.Pow(r2, 0.72)

	// Braiding blend varies smoothly along vertical axis.
	braidMix := tbrkpTileFBM(u, v, repeat*2, repeat, 3, seed^0x303)
	ridgeProfile := math.Max(r1*(0.75+0.25*braidMix), r2*(0.65+0.35*(1.0-braidMix)))

	// Deep continuous vertical fissures cutting between braided ridge bundles.
	grooveNoise := tbrkpTileRidgedFBM(u+braidWarp1*0.5, v, repeat*4, repeat, 4, seed^0x404)
	deepGroove := tbrkpSmoothstep(0.62, 0.92, grooveNoise)
	ridgeMask := tbrkpClamp(ridgeProfile*(1.0-0.55*deepGroove), 0, 1)

	// Stringy fibrous vertical micro-grain (strongly anisotropic).
	fiberMacro := tbrkpTileFBM(u+braidWarp1*0.35, v, repeat*16, repeat*2, 4, seed^0x505)
	fiberFine := tbrkpTileFBM(u+braidWarp2*0.25, v, repeat*36, repeat*4, 3, seed^0x606)
	fiberStrands := tbrkpTileRidgedFBM(u+braidWarp1*0.3, v, repeat*24, repeat*3, 3, seed^0x707)

	// Height combines thick braided ridges, deep grooves, and stringy fiber strands.
	h := 0.06 + 0.68*ridgeMask
	h += (fiberMacro - 0.5) * 0.14 * (0.35 + 0.65*ridgeMask)
	h += (fiberFine - 0.5) * 0.07
	h += (fiberStrands - 0.5) * 0.06 * ridgeMask

	// Color palette: rich reddish-mahogany, warm russet fibers, deep umber grooves, weathered silver-brown crests.
	mahogany := tbrkpRGB{0.46, 0.16, 0.10}
	russet := tbrkpRGB{0.58, 0.24, 0.13}
	deepGrooveCol := tbrkpRGB{0.09, 0.04, 0.03}
	weatheredCrest := tbrkpRGB{0.38, 0.30, 0.26}

	if hasTint {
		mahogany = tbrkpTintRGB(mahogany, tint, 0.60)
		russet = tbrkpTintRGB(russet, tint, 0.55)
		weatheredCrest = tbrkpTintRGB(weatheredCrest, tint, 0.45)
	}

	ridgeCol := tbrkpLerpRGB(mahogany, russet, tbrkpClamp(0.3+0.55*fiberMacro+0.25*(fiberStrands-0.5), 0, 1))

	// Sun-bleached / weathered fibrous crests controlled by -wear.
	crestMask := tbrkpSmoothstep(0.55, 0.92, ridgeMask) * (0.35 + 0.65*fiberFine)
	ridgeCol = tbrkpLerpRGB(ridgeCol, weatheredCrest, crestMask*wear*0.72)

	// Stringy fiber contrast.
	ridgeCol = tbrkpScaleRGB(ridgeCol, 0.84+0.28*fiberFine)

	// Deep shadowed grooves.
	col := tbrkpLerpRGB(deepGrooveCol, ridgeCol, tbrkpSmoothstep(0.08, 0.72, ridgeMask))

	// Roughness: fibrous matte bark (0.80..0.92), deep grooves near 0.97.
	rough := tbrkpLerp(0.97, 0.79+0.10*(1.0-fiberFine)+0.05*wear*crestMask, ridgeMask)

	// Strong AO inside deep vertical grooves.
	aoBias := tbrkpLerp(0.18, 0.97, tbrkpSmoothstep(0.05, 0.72, ridgeMask))
	aoBias -= (1.0 - fiberStrands) * 0.08 * ridgeMask

	return tbrkpSample{
		albedo:    col,
		height:    h,
		roughness: rough,
		aoBias:    aoBias,
	}
}

// tbrkpEvalMossy synthesizes damp dark boreal spruce bark with scaly rough plates
// colonized by thick olive-green moss patches and pale lichen speckles along crevices.
func tbrkpEvalMossy(u, v float64, repeat int, wear float64, hasTint bool, tint tbrkpRGB, seed uint64) tbrkpSample {
	// Tighter scaly spruce bark plates.
	warpU := (tbrkpTileFBM(u, v, repeat*3, repeat*3, 3, seed^0xA11) - 0.5) * 0.07
	warpV := (tbrkpTileFBM(u, v, repeat*3, repeat*2, 3, seed^0xA22) - 0.5) * 0.07

	scales := tbrkpTileVoronoi(u+warpU, v+warpV, repeat*3, repeat*3, seed^0xA33)
	microScales := tbrkpTileVoronoi(u-warpU*0.5, v+warpV*0.5, repeat*6, repeat*5, seed^0xA44)

	creviceMask := tbrkpSmoothstep(0.015, 0.13, scales.edge)
	subMask := tbrkpSmoothstep(0.01, 0.09, microScales.edge)
	barkMask := creviceMask * (0.68 + 0.32*subMask)

	barkGrain := tbrkpTileFBM(u, v, repeat*12, repeat*6, 4, seed^0xA55)
	barkMicro := tbrkpTileFBM(u, v, repeat*24, repeat*24, 3, seed^0xA66)

	barkH := 0.12 + barkMask*(0.42+0.20*scales.id+0.10*microScales.id)
	barkH += barkMask * (barkGrain - 0.5) * 0.12
	barkH += (barkMicro - 0.5) * 0.05

	// Dark damp boreal spruce palette.
	spruceDark := tbrkpRGB{0.14, 0.11, 0.09}
	spruceMid := tbrkpRGB{0.24, 0.19, 0.15}
	spruceCrevice := tbrkpRGB{0.06, 0.05, 0.04}
	if hasTint {
		spruceDark = tbrkpTintRGB(spruceDark, tint, 0.55)
		spruceMid = tbrkpTintRGB(spruceMid, tint, 0.65)
	}

	barkCol := tbrkpLerpRGB(spruceDark, spruceMid, tbrkpClamp(0.25+0.55*scales.id+0.25*(barkGrain-0.5), 0, 1))
	barkCol = tbrkpLerpRGB(spruceCrevice, barkCol, tbrkpSmoothstep(0.04, 0.65, barkMask))

	// Thick olive-green moss patches colonizing crevices and spreading with -wear.
	mossMacro := tbrkpTileFBM(u, v, repeat*2, repeat*2, 4, seed^0xB11)
	mossTuft := tbrkpTileFBM(u, v, repeat*16, repeat*16, 4, seed^0xB22)
	creviceBias := (1.0 - barkMask) * 0.42
	mossThreshold := 0.64 - 0.34*wear
	mossRaw := mossMacro*0.72 + mossTuft*0.28 + creviceBias
	mossMask := tbrkpSmoothstep(mossThreshold, mossThreshold+0.18, mossRaw)

	mossDeep := tbrkpRGB{0.12, 0.21, 0.07}
	mossOlive := tbrkpRGB{0.25, 0.37, 0.12}
	mossTip := tbrkpRGB{0.38, 0.48, 0.16}
	mossCol := tbrkpLerpRGB(mossDeep, mossOlive, tbrkpClamp(0.25+0.75*mossTuft, 0, 1))
	mossCol = tbrkpLerpRGB(mossCol, mossTip, tbrkpSmoothstep(0.55, 0.88, mossTuft)*0.65)

	// Pale crustose lichen speckles nestled along crevice rims and upper bark edges.
	lichenCell := tbrkpTileVoronoi(u+warpU*0.4, v+warpV*0.4, repeat*8, repeat*8, seed^0xC11)
	lichenCluster := tbrkpTileFBM(u, v, repeat*3, repeat*3, 3, seed^0xC22)
	lichenDisk := 1.0 - tbrkpSmoothstep(0.10, 0.26+0.08*wear, lichenCell.f1)
	lichenGate := tbrkpSmoothstep(0.52-0.15*wear, 0.72, lichenCluster) * tbrkpSmoothstep(0.25, 0.85, barkMask) * (1.0 - mossMask*0.85)
	lichenMask := tbrkpClamp(lichenDisk*lichenGate, 0, 1)
	lichenCol := tbrkpRGB{0.58, 0.63, 0.54}
	lichenCol = tbrkpScaleRGB(lichenCol, 0.88+0.20*barkMicro)

	// Combine height: thick puffy moss cushions raise crevices slightly; lichen adds thin crust.
	h := barkH + mossMask*(0.14+0.12*mossTuft) + lichenMask*0.03

	// Combine albedo.
	col := tbrkpLerpRGB(barkCol, mossCol, mossMask)
	col = tbrkpLerpRGB(col, lichenCol, lichenMask*0.85)

	// Roughness: damp spruce bark (~0.66..0.78), velvety matte moss (~0.92..0.97), chalky lichen (~0.88).
	dampBarkRough := tbrkpLerp(0.84, 0.66+0.12*(1.0-barkGrain), barkMask)
	rough := tbrkpLerp(dampBarkRough, 0.90+0.07*mossTuft, mossMask)
	rough = tbrkpLerp(rough, 0.88, lichenMask*0.85)

	// AO bias: dark crevices, softened slightly where moss fills the crevice.
	aoBias := tbrkpLerp(0.24, 0.94, tbrkpSmoothstep(0.04, 0.68, barkMask))
	aoBias = tbrkpLerp(aoBias, 0.72+0.20*mossTuft, mossMask*0.65)

	return tbrkpSample{
		albedo:    col,
		height:    h,
		roughness: rough,
		aoBias:    aoBias,
	}
}

func tbrkpBuildNormalMap(height []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			tl := height[ym*w+xm]
			tc := height[ym*w+x]
			tr := height[ym*w+xp]
			ml := height[y*w+xm]
			mr := height[y*w+xp]
			bl := height[yp*w+xm]
			bc := height[yp*w+x]
			br := height[yp*w+xp]

			dx := (tr + 2*mr + br) - (tl + 2*ml + bl)
			dy := (bl + 2*bc + br) - (tl + 2*tc + tr)

			nx := -dx * strength
			ny := -dy * strength
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			img.SetNRGBA(x, y, color.NRGBA{
				R: tbrkpToByte(nx*0.5 + 0.5),
				G: tbrkpToByte(ny*0.5 + 0.5),
				B: tbrkpToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func tbrkpBuildAOMap(height, aoBias []float64, w, h int) (*image.NRGBA, float64) {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	r1 := 1
	r2 := min(w, h) / 48
	if r2 < 2 {
		r2 = 2
	}
	if r2 > 8 {
		r2 = 8
	}

	offsets := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}

	var sumAO float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			hc := height[idx]

			var occ float64
			for _, off := range offsets {
				x1 := (x + off[0]*r1 + w) % w
				y1 := (y + off[1]*r1 + h) % h
				d1 := height[y1*w+x1] - hc
				if d1 > 0 {
					occ += d1 * 0.7
				}

				x2 := (x + off[0]*r2 + w) % w
				y2 := (y + off[1]*r2 + h) % h
				d2 := height[y2*w+x2] - hc
				if d2 > 0 {
					occ += d2 * 0.5
				}
			}
			occ /= float64(len(offsets))
			horizonAO := tbrkpClamp(1.0-occ*2.6, 0.20, 1.0)
			ao := tbrkpClamp(horizonAO*0.55+aoBias[idx]*0.45, 0.12, 1.0)
			sumAO += ao

			v := tbrkpToByte(ao)
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return img, sumAO / float64(w*h)
}

func tbrkpBuildGrayImage(buf []float64, w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := tbrkpToByte(buf[y*w+x])
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return img
}

func tbrkpSeamlessDiff(buf []float64, w, h int) float64 {
	if w < 2 || h < 2 {
		return 0
	}
	// Rows and columns interleave so a square tile sums in the same order as before WxH.
	var sum float64
	for i := 0; i < max(w, h); i++ {
		if i < h {
			sum += math.Abs(buf[i*w+0] - buf[i*w+(w-1)])
		}
		if i < w {
			sum += math.Abs(buf[0*w+i] - buf[(h-1)*w+i])
		}
	}
	return sum / float64(w+h)
}

func tbrkpHash2D(x, y int, seed uint64) uint64 {
	h := seed ^ uint64(int64(x))*0x9E3779B185EBCA87 ^ uint64(int64(y))*0xC2B2AE3D27D4EB4F
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return h
}

func tbrkpHashFloat(x, y int, seed uint64) float64 {
	return float64(tbrkpHash2D(x, y, seed)>>11) * (1.0 / (1 << 53))
}

func tbrkpModInt(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tbrkpTileValueNoise(u, v float64, fx, fy int, seed uint64) float64 {
	if fx < 1 {
		fx = 1
	}
	if fy < 1 {
		fy = 1
	}
	sx := u * float64(fx)
	sy := v * float64(fy)
	ix := int(math.Floor(sx))
	iy := int(math.Floor(sy))
	tx := sx - float64(ix)
	ty := sy - float64(iy)

	ux := tx * tx * (3.0 - 2.0*tx)
	uy := ty * ty * (3.0 - 2.0*ty)

	x0 := tbrkpModInt(ix, fx)
	x1 := tbrkpModInt(ix+1, fx)
	y0 := tbrkpModInt(iy, fy)
	y1 := tbrkpModInt(iy+1, fy)

	v00 := tbrkpHashFloat(x0, y0, seed)
	v10 := tbrkpHashFloat(x1, y0, seed)
	v01 := tbrkpHashFloat(x0, y1, seed)
	v11 := tbrkpHashFloat(x1, y1, seed)

	a := v00 + (v10-v00)*ux
	b := v01 + (v11-v01)*ux
	return a + (b-a)*uy
}

func tbrkpTileFBM(u, v float64, fx, fy, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	cfx, cfy := fx, fy
	for i := 0; i < octaves; i++ {
		sum += amp * tbrkpTileValueNoise(u, v, cfx, cfy, seed+uint64(i)*0x9E3779B9)
		norm += amp
		amp *= 0.5
		cfx *= 2
		cfy *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tbrkpTileRidgedFBM(u, v float64, fx, fy, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	cfx, cfy := fx, fy
	for i := 0; i < octaves; i++ {
		n := tbrkpTileValueNoise(u, v, cfx, cfy, seed+uint64(i)*0x517CC1B7)
		ridge := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * ridge * ridge
		norm += amp
		amp *= 0.5
		cfx *= 2
		cfy *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tbrkpTileVoronoi(u, v float64, fx, fy int, seed uint64) tbrkpVoronoiSample {
	if fx < 1 {
		fx = 1
	}
	if fy < 1 {
		fy = 1
	}
	sx := u * float64(fx)
	sy := v * float64(fy)
	ix := int(math.Floor(sx))
	iy := int(math.Floor(sy))
	fxFrac := sx - float64(ix)
	fyFrac := sy - float64(iy)

	f1 := 1e9
	f2 := 1e9
	var bestID, bestID2 float64

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := tbrkpModInt(ix+dx, fx)
			cy := tbrkpModInt(iy+dy, fy)

			px := float64(dx) + 0.12 + 0.76*tbrkpHashFloat(cx, cy, seed^0x13579BDF)
			py := float64(dy) + 0.12 + 0.76*tbrkpHashFloat(cx, cy, seed^0x2468ACE0)

			ddx := px - fxFrac
			ddy := py - fyFrac
			d := math.Sqrt(ddx*ddx + ddy*ddy)

			if d < f1 {
				f2 = f1
				f1 = d
				bestID = tbrkpHashFloat(cx, cy, seed^0x55AA55AA)
				bestID2 = tbrkpHashFloat(cx, cy, seed^0xAA55AA55)
			} else if d < f2 {
				f2 = d
			}
		}
	}

	return tbrkpVoronoiSample{
		f1:   f1,
		f2:   f2,
		edge: f2 - f1,
		id:   bestID,
		id2:  bestID2,
	}
}

func tbrkpClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tbrkpLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tbrkpSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tbrkpClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tbrkpLerpRGB(a, b tbrkpRGB, t float64) tbrkpRGB {
	t = tbrkpClamp(t, 0, 1)
	return tbrkpRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tbrkpScaleRGB(c tbrkpRGB, s float64) tbrkpRGB {
	return tbrkpRGB{
		r: tbrkpClamp(c.r*s, 0, 1),
		g: tbrkpClamp(c.g*s, 0, 1),
		b: tbrkpClamp(c.b*s, 0, 1),
	}
}

func tbrkpTintRGB(base, tint tbrkpRGB, strength float64) tbrkpRGB {
	lum := tbrkpLuma(base)
	tintLum := math.Max(0.08, tbrkpLuma(tint))
	scale := lum / tintLum
	shifted := tbrkpRGB{
		r: tbrkpClamp(tint.r*scale, 0, 1),
		g: tbrkpClamp(tint.g*scale, 0, 1),
		b: tbrkpClamp(tint.b*scale, 0, 1),
	}
	return tbrkpLerpRGB(base, shifted, strength)
}

func tbrkpLuma(c tbrkpRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func tbrkpToByte(v float64) uint8 {
	v = tbrkpClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}
