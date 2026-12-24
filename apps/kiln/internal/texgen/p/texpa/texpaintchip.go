package texpa

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	tpntcDefaultSize   = 512
	tpntcMinSize       = 16
	tpntcMaxSize       = 4096
	tpntcDefaultRepeat = 3
	tpntcMinRepeat     = 1
	tpntcMaxRepeat     = 32
	tpntcDefaultWear   = 0.45
	tpntcMinWear       = 0.0
	tpntcMaxWear       = 1.0
	tpntcDefaultSeed   = int64(42)
	tpntcDefaultStyle  = "industrial"
)

var TexpaintchipCommand = &clikit.Command{
	Name:    "texpaintchip",
	Summary: "Synthesize seamless procedural chipped and peeling paint PBR textures (industrial machinery enamel, distressed coastal wood, and battle-worn military armor)",
	Define:  tpntcDefine,
}

type tpntcOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tpntcReport struct {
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
	ContrastStdDev   float64 `json:"contrastStdDev"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MeanHeight       float64 `json:"meanHeight"`
	ExposedFraction  float64 `json:"exposedFraction"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tpntcResult struct {
	clikit.Result
	tpntcReport
}

type tpntcRGB struct {
	r, g, b float64
}

type tpntcSample struct {
	albedo    tpntcRGB
	roughness float64
	height    float64
	lipAO     float64
	exposed   bool
}

type tpntcMaps struct {
	size      int
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    tpntcReport
}

func tpntcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR PNG maps: albedo.png, normal.png, roughness.png, ao.png, height.png (required)")
	fs.StringVar(&styleStr, "style", tpntcDefaultStyle, "chipped paint surface `style` (industrial, wood, military)")
	size := clikit.SizeVar(fs, tpntcDefaultSize, tpntcMinSize, tpntcMaxSize)
	fs.IntVar(&repeat, "repeat", tpntcDefaultRepeat, fmt.Sprintf("periodic pattern `repeat` count per tile (%d..%d)", tpntcMinRepeat, tpntcMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex color override for the top paint coat")
	fs.Float64Var(&wear, "wear", tpntcDefaultWear, fmt.Sprintf("peeling, chipping, and weathering `intensity` (%g..%g)", tpntcMinWear, tpntcMaxWear))
	fs.Int64Var(&seed, "seed", tpntcDefaultSeed, "deterministic integer `seed` for flake pattern, grain, and corrosion")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex paintchip takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex paintchip requires -o <directory>")
		}

		style, err := tpntcParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tpntcCheckIntRange("repeat", repeat, tpntcMinRepeat, tpntcMaxRepeat); err != nil {
			return err
		}
		if err := tpntcCheckFloatRange("wear", wear, tpntcMinWear, tpntcMaxWear); err != nil {
			return err
		}

		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tpntcParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tpntcOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tpntcGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := tpntcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texpaintchip"},
			tpntcReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, exposed=%.3f, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat,
				report.Wear, report.Seed, report.ExposedFraction, report.MeanLuminance,
				report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tpntcParseStyle(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "industrial", "wood", "military":
		return strings.ToLower(strings.TrimSpace(s)), nil
	default:
		return "", fmt.Errorf("expected industrial, wood, or military, got %q", s)
	}
}

func tpntcCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tpntcCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tpntcParseHexColor(s string) (tpntcRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tpntcRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tpntcRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tpntcRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tpntcGenerateFiles(opts tpntcOptions) (tpntcReport, error) {
	maps, err := tpntcSynthesize(opts)
	if err != nil {
		return tpntcReport{}, err
	}

	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return tpntcReport{}, fmt.Errorf("create output directory %s: %w", opts.OutDir, err)
	}

	albedoPath := filepath.Join(opts.OutDir, "albedo.png")
	normalPath := filepath.Join(opts.OutDir, "normal.png")
	roughnessPath := filepath.Join(opts.OutDir, "roughness.png")
	aoPath := filepath.Join(opts.OutDir, "ao.png")
	heightPath := filepath.Join(opts.OutDir, "height.png")

	files := []struct {
		path string
		img  *image.NRGBA
	}{
		{albedoPath, maps.albedo},
		{normalPath, maps.normal},
		{roughnessPath, maps.roughness},
		{aoPath, maps.ao},
		{heightPath, maps.height},
	}
	for _, f := range files {
		if err := tpntcWritePNG(f.path, f.img); err != nil {
			return tpntcReport{}, err
		}
	}

	rep := maps.report
	rep.OutDir = opts.OutDir
	rep.Albedo = albedoPath
	rep.Normal = normalPath
	rep.Roughness = roughnessPath
	rep.AO = aoPath
	rep.Height = heightPath
	return rep, nil
}

func tpntcWritePNG(path string, img *image.NRGBA) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	encErr := png.Encode(f, img)
	closeErr := f.Close()
	if encErr != nil {
		return fmt.Errorf("encode %s: %w", path, encErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", path, closeErr)
	}
	return nil
}

func tpntcSynthesize(opts tpntcOptions) (*tpntcMaps, error) {
	if opts.Width < tpntcMinSize || opts.Width > tpntcMaxSize || opts.Height < tpntcMinSize || opts.Height > tpntcMaxSize {
		return nil, fmt.Errorf("invalid size %dx%d", opts.Width, opts.Height)
	}
	if opts.Repeat < tpntcMinRepeat || opts.Repeat > tpntcMaxRepeat {
		return nil, fmt.Errorf("invalid repeat %d", opts.Repeat)
	}

	hasTint := false
	var tintColor tpntcRGB
	if strings.TrimSpace(opts.Tint) != "" {
		c, err := tpntcParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintColor = c
		hasTint = true
	}

	w, h := opts.Width, opts.Height
	total := w * h
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	heightBuf := make([]float64, total)
	lipAOBuf := make([]float64, total)
	lumaBuf := make([]float64, total)

	seed := tpntcSplitMix64(uint64(opts.Seed) ^ 0x9E3779B97F4A7C15)

	var sumLuma, sumRough, sumHeight float64
	var exposedCount int

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		rowOff := y * w
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW

			var s tpntcSample
			switch opts.Style {
			case "industrial":
				s = tpntcEvalIndustrial(u, v, opts.Repeat, opts.Wear, hasTint, tintColor, seed)
			case "wood":
				s = tpntcEvalWood(u, v, opts.Repeat, opts.Wear, hasTint, tintColor, seed)
			case "military":
				s = tpntcEvalMilitary(u, v, opts.Repeat, opts.Wear, hasTint, tintColor, seed)
			default:
				return nil, fmt.Errorf("unsupported style %q", opts.Style)
			}

			r := tpntcClamp01(s.albedo.r)
			g := tpntcClamp01(s.albedo.g)
			b := tpntcClamp01(s.albedo.b)
			rough := tpntcClamp01(s.roughness)
			hv := tpntcClamp01(s.height)

			idx := rowOff + x
			heightBuf[idx] = hv
			lipAOBuf[idx] = tpntcClamp01(s.lipAO)

			luma := 0.2126*r + 0.7152*g + 0.0722*b
			lumaBuf[idx] = luma
			sumLuma += luma
			sumRough += rough
			sumHeight += hv
			if s.exposed {
				exposedCount++
			}

			off := albedoImg.PixOffset(x, y)
			albedoImg.Pix[off+0] = tpntcToByte(r)
			albedoImg.Pix[off+1] = tpntcToByte(g)
			albedoImg.Pix[off+2] = tpntcToByte(b)
			albedoImg.Pix[off+3] = 255

			rb := tpntcToByte(rough)
			roughImg.Pix[off+0] = rb
			roughImg.Pix[off+1] = rb
			roughImg.Pix[off+2] = rb
			roughImg.Pix[off+3] = 255

			hb := tpntcToByte(hv)
			heightImg.Pix[off+0] = hb
			heightImg.Pix[off+1] = hb
			heightImg.Pix[off+2] = hb
			heightImg.Pix[off+3] = 255
		}
	}

	// Derive seamless tangent-space normals and multi-radius horizon AO from the periodic height field.
	normalStrength := 6.5
	switch opts.Style {
	case "industrial":
		normalStrength = 7.8
	case "wood":
		normalStrength = 5.6
	case "military":
		normalStrength = 6.2
	}
	// Scale normal strength slightly with resolution so small test sizes stay crisp; each axis spans one tile, so the slope along it scales with that side.
	normalScaleX := min(max(normalStrength*(float64(w)/256.0), 2.2), 12.0)
	normalScaleY := min(max(normalStrength*(float64(h)/256.0), 2.2), 12.0)

	tpntcComputeNormals(heightBuf, w, h, normalScaleX, normalScaleY, normalImg)
	meanAO := tpntcComputeAO(heightBuf, lipAOBuf, w, h, aoImg)

	invTotal := 1.0 / float64(total)
	meanLuma := sumLuma * invTotal
	var sumVar float64
	for _, lv := range lumaBuf {
		d := lv - meanLuma
		sumVar += d * d
	}
	stdDev := math.Sqrt(sumVar * invTotal)

	seamDiff := tpntcSeamlessMetric(albedoImg)

	rep := tpntcReport{
		Style:            opts.Style,
		Resolution:       [2]int{w, h},
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    tpntcRound4(meanLuma),
		ContrastStdDev:   tpntcRound4(stdDev),
		MeanRoughness:    tpntcRound4(sumRough * invTotal),
		MeanAO:           tpntcRound4(meanAO),
		MeanHeight:       tpntcRound4(sumHeight * invTotal),
		ExposedFraction:  tpntcRound4(float64(exposedCount) * invTotal),
		SeamlessEdgeDiff: tpntcRound4(seamDiff),
	}
	if w == h {
		rep.Size = w
	}

	return &tpntcMaps{
		size:      w,
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    rep,
	}, nil
}

// tpntcEvalIndustrial synthesizes chipped faded safety-blue/yellow factory machinery enamel
// flaking away in crisp stepped layers to expose grey primer and corroded dark steel underneath.
func tpntcEvalIndustrial(u, v float64, repeat int, wear float64, hasTint bool, tintColor tpntcRGB, seed uint64) tpntcSample {
	// Panel seam grid (periodic with repeat).
	pu := math.Mod(u*float64(repeat), 1.0)
	pv := math.Mod(v*float64(repeat), 1.0)
	seamDistU := math.Min(pu, 1.0-pu)
	seamDistV := math.Min(pv, 1.0-pv)
	seamDist := math.Min(seamDistU, seamDistV)
	seamGroove := 1.0 - tpntcSmoothstep(0.0, 0.022, seamDist)
	seamWearBoost := (1.0 - tpntcSmoothstep(0.0, 0.14, seamDist)) * (0.28 + 0.35*wear)

	// Domain-warped coordinates for organic jagged flaking edges.
	wu, wv := tpntcDomainWarp(u, v, repeat*2, repeat*2, 0.055/float64(repeat), seed^0x11)
	wu2, wv2 := tpntcDomainWarp(wu, wv, repeat*5, repeat*5, 0.022/float64(repeat), seed^0x22)

	// Combine macro peeling patches, cellular flake islands, and jagged ridged edges.
	macroNoise := tpntcFBM(wu, wv, repeat*2, repeat*2, 4, 2, 0.52, seed^0x33)
	f1, _, edgeDist, cellID := tpntcVoronoi(wu2, wv2, repeat*4, repeat*4, 0.85, seed^0x44)
	cellRand := tpntcHashUintToFloat(cellID)
	microEdge := tpntcFBM(u, v, repeat*12, repeat*12, 3, 2, 0.5, seed^0x55)

	// Chip field: higher values = more likely to be chipped away.
	chipField := 0.54*macroNoise + 0.24*cellRand + 0.14*(1.0-tpntcClamp01(edgeDist*2.2)) + 0.08*microEdge + seamWearBoost
	// Threshold shifts smoothly with wear (0.0 -> almost intact; 1.0 -> heavily flaked).
	chipThresh := 0.94 - 0.66*wear
	delta := chipField - chipThresh

	// Stepped layers:
	//   delta < 0              -> intact enamel topcoat
	//   0 <= delta < primerW   -> exposed grey zinc-chromate primer halo
	//   delta >= primerW       -> corroded dark steel + rust core
	primerW := 0.055 + 0.035*tpntcFBM(u, v, repeat*6, repeat*6, 2, 2, 0.5, seed^0x66)
	paintMask := 1.0 - tpntcSmoothstep(-0.008, 0.008, delta)
	primerMask := tpntcSmoothstep(-0.006, 0.008, delta) * (1.0 - tpntcSmoothstep(primerW-0.008, primerW+0.008, delta))
	steelMask := tpntcSmoothstep(primerW-0.008, primerW+0.008, delta)

	// Raised curled paint lip right inside the intact paint boundary.
	lipZone := tpntcSmoothstep(-0.055, -0.012, delta) * paintMask
	// Undercut shadow right outside the paint edge on the exposed primer.
	lipShadow := tpntcSmoothstep(-0.004, 0.012, delta) * (1.0 - tpntcSmoothstep(0.014, 0.042, delta))

	// Layer 3: Faded safety-blue machinery enamel with subtle safety-yellow accent band variation.
	fadeNoise := tpntcFBM(u, v, repeat*3, repeat*3, 3, 2, 0.5, seed^0x77)
	hammered := tpntcFBM(u, v, repeat*16, repeat*16, 2, 2, 0.5, seed^0x88)
	var paintBase tpntcRGB
	if hasTint {
		paintBase = tpntcMixRGB(tintColor, tpntcScaleRGB(tintColor, 0.78), 0.35*fadeNoise)
	} else {
		safetyBlue := tpntcRGB{r: 0.16, g: 0.36, b: 0.52}
		fadedBlue := tpntcRGB{r: 0.31, g: 0.47, b: 0.57}
		safetyYellow := tpntcRGB{r: 0.78, g: 0.58, b: 0.14}
		paintBase = tpntcMixRGB(safetyBlue, fadedBlue, tpntcSmoothstep(0.32, 0.74, fadeNoise))
		// Subtle worn safety-yellow stencil/stripe near bottom edge of each machinery panel.
		stripeMask := tpntcSmoothstep(0.07, 0.09, pv) * (1.0 - tpntcSmoothstep(0.16, 0.18, pv))
		paintBase = tpntcMixRGB(paintBase, safetyYellow, stripeMask*0.88)
	}
	// Slight chalky fade near peeling edge.
	paintColor := tpntcMixRGB(paintBase, tpntcRGB{r: 0.62, g: 0.67, b: 0.70}, 0.22*lipZone)
	paintColor = tpntcScaleRGB(paintColor, 0.94+0.12*hammered)
	paintRough := 0.27 + 0.12*fadeNoise + 0.08*lipZone - 0.04*hammered
	paintHeight := 0.84 + 0.04*hammered + 0.09*lipZone

	// Layer 2: Grey zinc-chromate industrial primer.
	primerGrain := tpntcFBM(u, v, repeat*10, repeat*10, 3, 2, 0.5, seed^0x99)
	primerColor := tpntcMixRGB(tpntcRGB{r: 0.48, g: 0.50, b: 0.52}, tpntcRGB{r: 0.61, g: 0.62, b: 0.60}, primerGrain)
	primerRough := 0.68 + 0.12*primerGrain
	primerHeight := 0.55 + 0.05*primerGrain

	// Layer 1: Dark gunmetal steel & corroded orange-brown pitted rust.
	rustField := tpntcFBM(wu2, wv2, repeat*6, repeat*6, 4, 2, 0.55, seed^0xAA)
	rustRidge := tpntcRidgedFBM(u, v, repeat*8, repeat*8, 3, seed^0xBB)
	rustPits := tpntcFBM(u, v, repeat*20, repeat*20, 2, 2, 0.5, seed^0xCC)
	rustMask := tpntcSmoothstep(0.38-0.18*wear, 0.68-0.14*wear, 0.65*rustField+0.35*rustRidge)

	darkSteel := tpntcMixRGB(tpntcRGB{r: 0.18, g: 0.20, b: 0.23}, tpntcRGB{r: 0.30, g: 0.32, b: 0.35}, f1)
	deepRust := tpntcRGB{r: 0.28, g: 0.12, b: 0.06}
	brightRust := tpntcRGB{r: 0.56, g: 0.24, b: 0.09}
	rustColor := tpntcMixRGB(deepRust, brightRust, tpntcSmoothstep(0.25, 0.78, rustPits))

	steelColor := tpntcMixRGB(darkSteel, rustColor, rustMask)
	steelRough := tpntcLerp(0.40, 0.91, rustMask) + 0.04*(rustPits-0.5)
	steelHeight := 0.26 + 0.08*(1.0-rustMask) - 0.10*rustMask*rustPits

	// Blend all 3 stepped layers.
	albedo := tpntcRGB{
		r: paintColor.r*paintMask + primerColor.r*primerMask + steelColor.r*steelMask,
		g: paintColor.g*paintMask + primerColor.g*primerMask + steelColor.g*steelMask,
		b: paintColor.b*paintMask + primerColor.b*primerMask + steelColor.b*steelMask,
	}
	roughness := paintRough*paintMask + primerRough*primerMask + steelRough*steelMask
	height := paintHeight*paintMask + primerHeight*primerMask + steelHeight*steelMask

	// Deepen and darken panel seams.
	albedo = tpntcMixRGB(albedo, tpntcRGB{r: 0.10, g: 0.09, b: 0.08}, seamGroove*0.75)
	roughness = tpntcLerp(roughness, 0.92, seamGroove)
	height = tpntcLerp(height, 0.08, seamGroove)

	lipAO := 1.0 - 0.48*lipShadow - 0.55*seamGroove
	return tpntcSample{
		albedo:    albedo,
		roughness: roughness,
		height:    height,
		lipAO:     lipAO,
		exposed:   paintMask < 0.5,
	}
}

// tpntcEvalWood synthesizes distressed weathered coastal timber planks coated in peeling
// chalky white/turquoise paint cracking along underlying directional wood grain fibers.
func tpntcEvalWood(u, v float64, repeat int, wear float64, hasTint bool, tintColor tpntcRGB, seed uint64) tpntcSample {
	planks := repeat * 2
	plankPos := v * float64(planks)
	plankIdx := int(math.Floor(plankPos)) % planks
	if plankIdx < 0 {
		plankIdx += planks
	}
	plankV := plankPos - math.Floor(plankPos)

	// Per-plank deterministic offset and tone shift.
	plankSeed := tpntcHash2(plankIdx, 17, seed^0x201)
	plankShiftU := tpntcHashUintToFloat(plankSeed)
	plankTone := 0.90 + 0.20*tpntcHashUintToFloat(tpntcSplitMix64(plankSeed^0x55))

	// Horizontal plank bevel groove + staggered periodic butt joint.
	edgeV := math.Min(plankV, 1.0-plankV)
	plankGroove := 1.0 - tpntcSmoothstep(0.0, 0.045, edgeV)
	buttU := math.Mod(u*float64(repeat)+plankShiftU, 1.0)
	buttEdge := math.Min(buttU, 1.0-buttU)
	buttGroove := 1.0 - tpntcSmoothstep(0.0, 0.012, buttEdge)
	groove := math.Max(plankGroove, buttGroove*0.85)

	// Directional wood grain fibers running horizontally along U (stretched in U, dense in V).
	gu := math.Mod(u+plankShiftU, 1.0)
	gv := v
	grainWarp := tpntcFBM(gu, gv, repeat*2, planks*2, 3, 2, 0.5, seed^0x202)
	ringCoord := (plankV*6.0 + 1.8*grainWarp) * math.Pi * 2.0
	woodRings := 0.5 + 0.5*math.Sin(ringCoord)
	fineFibers := tpntcFBM(gu, gv, repeat*3, planks*16, 4, 2, 0.55, seed^0x203)
	splinterRidges := tpntcRidgedFBM(gu, gv, repeat*2, planks*12, 3, seed^0x204)
	woodGrain := 0.45*fineFibers + 0.30*woodRings + 0.25*splinterRidges

	// Grain-aligned paint peeling field: paint separates along plank edges and soft grain channels.
	peelPatch := tpntcFBM(gu, gv, repeat*2, planks*3, 4, 2, 0.52, seed^0x205)
	edgePeel := (1.0 - tpntcSmoothstep(0.0, 0.22, edgeV)) * (0.30 + 0.35*wear)
	peelField := 0.46*peelPatch + 0.34*fineFibers + 0.20*splinterRidges + edgePeel
	peelThresh := 0.90 - 0.62*wear
	delta := peelField - peelThresh

	// Crisp paint peel mask + fine longitudinal desiccation cracks along wood grain.
	paintMask := 1.0 - tpntcSmoothstep(-0.012, 0.012, delta)
	crackSignal := tpntcRidgedFBM(gu, gv, repeat*4, planks*18, 2, seed^0x206)
	crackLine := tpntcSmoothstep(0.86-0.08*wear, 0.96-0.04*wear, crackSignal) * paintMask

	lipZone := tpntcSmoothstep(-0.06, -0.01, delta) * paintMask
	lipShadow := tpntcSmoothstep(-0.005, 0.015, delta) * (1.0 - tpntcSmoothstep(0.018, 0.048, delta))

	// Paint coat: shabby-chic chalky off-white with coastal turquoise undercoat bleed.
	chalkVar := tpntcFBM(u, v, repeat*6, planks*4, 3, 2, 0.5, seed^0x207)
	undercoatMask := tpntcSmoothstep(0.45, 0.72, tpntcFBM(gu, gv, repeat*3, planks*4, 3, 2, 0.5, seed^0x208)+0.25*lipZone)
	var topCoat tpntcRGB
	if hasTint {
		topCoat = tpntcMixRGB(tintColor, tpntcRGB{r: 0.90, g: 0.89, b: 0.85}, 0.20*chalkVar)
	} else {
		chalkWhite := tpntcRGB{r: 0.89, g: 0.87, b: 0.82}
		warmCream := tpntcRGB{r: 0.80, g: 0.77, b: 0.71}
		coastalTurquoise := tpntcRGB{r: 0.34, g: 0.62, b: 0.62}
		topCoat = tpntcMixRGB(warmCream, chalkWhite, chalkVar)
		topCoat = tpntcMixRGB(topCoat, coastalTurquoise, undercoatMask*0.72)
	}
	paintColor := tpntcScaleRGB(topCoat, 0.92+0.12*plankTone)
	// Subtle wood grain telegraphing through thin chalk paint.
	paintColor = tpntcScaleRGB(paintColor, 0.94+0.10*fineFibers)
	paintRough := 0.70 + 0.14*chalkVar + 0.06*lipZone
	paintHeight := 0.78 + 0.05*fineFibers + 0.06*lipZone - 0.24*crackLine

	// Underlying weathered coastal driftwood timber.
	driftDark := tpntcRGB{r: 0.30, g: 0.26, b: 0.22}
	driftSilver := tpntcRGB{r: 0.53, g: 0.49, b: 0.43}
	driftWarm := tpntcRGB{r: 0.45, g: 0.37, b: 0.29}
	woodColor := tpntcMixRGB(driftDark, tpntcMixRGB(driftWarm, driftSilver, 0.55), woodGrain)
	woodColor = tpntcScaleRGB(woodColor, plankTone)
	woodRough := 0.83 + 0.12*(1.0-woodGrain)
	woodHeight := 0.24 + 0.24*woodGrain

	albedo := tpntcMixRGB(woodColor, paintColor, paintMask)
	albedo = tpntcMixRGB(albedo, driftDark, crackLine*0.70)
	roughness := tpntcLerp(woodRough, paintRough, paintMask)
	roughness = tpntcLerp(roughness, 0.94, crackLine)
	height := tpntcLerp(woodHeight, paintHeight, paintMask)

	// Deepen plank grooves.
	albedo = tpntcMixRGB(albedo, tpntcRGB{r: 0.12, g: 0.10, b: 0.09}, groove*0.80)
	roughness = tpntcLerp(roughness, 0.96, groove)
	height = tpntcLerp(height, 0.06, groove)

	lipAO := 1.0 - 0.42*lipShadow - 0.35*crackLine - 0.58*groove
	return tpntcSample{
		albedo:    albedo,
		roughness: roughness,
		height:    height,
		lipAO:     lipAO,
		exposed:   paintMask < 0.5,
	}
}

// tpntcEvalMilitary synthesizes rugged olive-drab armored vehicle hull paint scarred by
// angular metallic edge chips, primer halos, subtle scratch lines, and matte tactical camo finish.
func tpntcEvalMilitary(u, v float64, repeat int, wear float64, hasTint bool, tintColor tpntcRGB, seed uint64) tpntcSample {
	// Heavy welded armor plate grid.
	pu := math.Mod(u*float64(repeat), 1.0)
	pv := math.Mod(v*float64(repeat), 1.0)
	edgeDistPlate := math.Min(math.Min(pu, 1.0-pu), math.Min(pv, 1.0-pv))
	weldSeam := 1.0 - tpntcSmoothstep(0.0, 0.018, edgeDistPlate)
	edgeWear := (1.0 - tpntcSmoothstep(0.0, 0.13, edgeDistPlate)) * (0.34 + 0.40*wear)

	// Angular faceted chips using jittered Voronoi with crisp high-frequency domain warp.
	wu, wv := tpntcDomainWarp(u, v, repeat*4, repeat*4, 0.032/float64(repeat), seed^0x301)
	f1, _, vEdge, cellID := tpntcVoronoi(wu, wv, repeat*6, repeat*6, 0.92, seed^0x302)
	cellHash := tpntcHashUintToFloat(cellID)
	macroChip := tpntcFBM(wu, wv, repeat*2, repeat*2, 4, 2, 0.5, seed^0x303)
	jagged := tpntcRidgedFBM(u, v, repeat*10, repeat*10, 3, seed^0x304)

	chipField := 0.42*macroChip + 0.32*cellHash + 0.16*(1.0-tpntcClamp01(vEdge*2.5)) + 0.10*jagged + edgeWear
	chipThresh := 0.95 - 0.60*wear
	delta := chipField - chipThresh

	// Thin crisp military oxide primer halo around each angular chip.
	haloW := 0.042 + 0.018*jagged
	paintMask := 1.0 - tpntcSmoothstep(-0.007, 0.007, delta)
	primerMask := tpntcSmoothstep(-0.006, 0.007, delta) * (1.0 - tpntcSmoothstep(haloW-0.007, haloW+0.007, delta))
	metalMask := tpntcSmoothstep(haloW-0.007, haloW+0.007, delta)

	// Periodic directional scratch lines cutting across the armor hull.
	scratch1 := tpntcPeriodicScratch(u, v, repeat*3, repeat*1, 0.12, seed^0x305)
	scratch2 := tpntcPeriodicScratch(u, v, repeat*2, -repeat*3, 0.10, seed^0x306)
	scratchMask := tpntcClamp01(math.Max(scratch1, scratch2) * (0.35 + 0.85*wear))

	// Scratches cut through paint & primer to expose bright steel.
	effectivePaint := paintMask * (1.0 - scratchMask)
	effectivePrimer := primerMask * (1.0 - scratchMask)
	effectiveMetal := tpntcClamp01(metalMask + scratchMask*(1.0-metalMask))

	lipZone := tpntcSmoothstep(-0.04, -0.008, delta) * effectivePaint
	lipShadow := tpntcSmoothstep(-0.004, 0.010, delta) * (1.0 - tpntcSmoothstep(0.012, 0.036, delta))

	// Rolled homogeneous armor (RHA) micro-pitting underneath the matte paint.
	rhaPit := tpntcFBM(u, v, repeat*16, repeat*16, 3, 2, 0.5, seed^0x307)

	// Layer 3: Matte tactical olive-drab camo finish.
	camoPatch := tpntcFBM(u, v, repeat*2, repeat*2, 3, 2, 0.5, seed^0x308)
	dustNoise := tpntcFBM(u, v, repeat*8, repeat*8, 3, 2, 0.5, seed^0x309)
	var paintColor tpntcRGB
	if hasTint {
		darkTint := tpntcScaleRGB(tintColor, 0.72)
		paintColor = tpntcMixRGB(darkTint, tintColor, tpntcSmoothstep(0.35, 0.65, camoPatch))
	} else {
		oliveDrab := tpntcRGB{r: 0.29, g: 0.33, b: 0.22}
		darkField := tpntcRGB{r: 0.21, g: 0.24, b: 0.17}
		khakiDust := tpntcRGB{r: 0.37, g: 0.36, b: 0.27}
		paintColor = tpntcMixRGB(darkField, oliveDrab, tpntcSmoothstep(0.34, 0.66, camoPatch))
		paintColor = tpntcMixRGB(paintColor, khakiDust, 0.22*dustNoise)
	}
	paintColor = tpntcScaleRGB(paintColor, 0.94+0.10*rhaPit)
	paintRough := 0.74 + 0.13*dustNoise - 0.04*rhaPit
	paintHeight := 0.79 + 0.04*rhaPit + 0.04*lipZone

	// Layer 2: Oxide-red / zinc-chromate military primer halo.
	primerColor := tpntcMixRGB(tpntcRGB{r: 0.45, g: 0.22, b: 0.15}, tpntcRGB{r: 0.54, g: 0.47, b: 0.30}, dustNoise*0.55)
	primerRough := 0.70 + 0.10*rhaPit
	primerHeight := 0.54 + 0.04*rhaPit

	// Layer 1: Bare armored steel & bright scratch gouges.
	steelBase := tpntcMixRGB(tpntcRGB{r: 0.36, g: 0.39, b: 0.42}, tpntcRGB{r: 0.56, g: 0.59, b: 0.62}, tpntcClamp01(0.45*f1+0.55*scratchMask))
	steelRough := tpntcLerp(0.36, 0.22, scratchMask) + 0.08*(1.0-rhaPit)
	steelHeight := 0.30 + 0.05*rhaPit - 0.10*scratchMask

	albedo := tpntcRGB{
		r: paintColor.r*effectivePaint + primerColor.r*effectivePrimer + steelBase.r*effectiveMetal,
		g: paintColor.g*effectivePaint + primerColor.g*effectivePrimer + steelBase.g*effectiveMetal,
		b: paintColor.b*effectivePaint + primerColor.b*effectivePrimer + steelBase.b*effectiveMetal,
	}
	roughness := paintRough*effectivePaint + primerRough*effectivePrimer + steelRough*effectiveMetal
	height := paintHeight*effectivePaint + primerHeight*effectivePrimer + steelHeight*effectiveMetal

	// Weld seam bead & crevice darkening.
	albedo = tpntcMixRGB(albedo, tpntcRGB{r: 0.14, g: 0.15, b: 0.13}, weldSeam*0.65)
	roughness = tpntcLerp(roughness, 0.85, weldSeam)
	height = tpntcLerp(height, 0.16, weldSeam)

	lipAO := 1.0 - 0.42*lipShadow - 0.30*scratchMask - 0.48*weldSeam
	return tpntcSample{
		albedo:    albedo,
		roughness: roughness,
		height:    height,
		lipAO:     lipAO,
		exposed:   effectivePaint < 0.5,
	}
}

// tpntcPeriodicScratch generates seamless directional scratch streaks using integer periodic frequencies.
func tpntcPeriodicScratch(u, v float64, freqU, freqV int, width float64, seed uint64) float64 {
	// Periodic coordinate along diagonal lines: freqU*u + freqV*v is periodic by 1 on [0,1)^2.
	coord := u*float64(freqU) + v*float64(freqV)
	warp := tpntcValueNoise(u, v, tpntcAbsInt(freqU)+2, tpntcAbsInt(freqV)+2, seed^0x71)
	phase := coord + 0.18*(warp-0.5)
	frac := phase - math.Floor(phase)
	dist := math.Min(frac, 1.0-frac)
	line := 1.0 - tpntcSmoothstep(0.0, width*0.28, dist)

	// Gate streaks intermittently along their length so scratches are finite dashes.
	gate := tpntcFBM(u, v, tpntcAbsInt(freqU)+3, tpntcAbsInt(freqV)+3, 3, 2, 0.5, seed^0x72)
	return line * tpntcSmoothstep(0.58, 0.78, gate)
}

func tpntcComputeNormals(heightBuf []float64, w, h int, strengthX, strengthY float64, dst *image.NRGBA) {
	sample := func(x, y int) float64 {
		wx := (x%w + w) % w
		wy := (y%h + h) % h
		return heightBuf[wy*w+wx]
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			tl := sample(x-1, y-1)
			t := sample(x, y-1)
			tr := sample(x+1, y-1)
			l := sample(x-1, y)
			r := sample(x+1, y)
			bl := sample(x-1, y+1)
			b := sample(x, y+1)
			br := sample(x+1, y+1)

			// 3x3 Sobel gradient on periodic height field.
			dx := (tr + 2.0*r + br) - (tl + 2.0*l + bl)
			dy := (bl + 2.0*b + br) - (tl + 2.0*t + tr)

			nx := -dx * strengthX * 0.25
			ny := -dy * strengthY * 0.25
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			off := dst.PixOffset(x, y)
			dst.Pix[off+0] = tpntcToByte(nx*0.5 + 0.5)
			dst.Pix[off+1] = tpntcToByte(ny*0.5 + 0.5)
			dst.Pix[off+2] = tpntcToByte(nz*0.5 + 0.5)
			dst.Pix[off+3] = 255
		}
	}
}

func tpntcComputeAO(heightBuf, lipAOBuf []float64, w, h int, dst *image.NRGBA) float64 {
	sample := func(x, y int) float64 {
		wx := (x%w + w) % w
		wy := (y%h + h) % h
		return heightBuf[wy*w+wx]
	}

	dirs := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}
	radii := [3]int{1, 2, 4}
	weights := [3]float64{0.50, 0.32, 0.18}

	var sumAO float64
	for y := 0; y < h; y++ {
		rowOff := y * w
		for x := 0; x < w; x++ {
			hc := heightBuf[rowOff+x]
			var occ float64
			for ri, rad := range radii {
				var ringOcc float64
				for _, d := range dirs {
					hn := sample(x+d[0]*rad, y+d[1]*rad)
					diff := hn - hc
					if diff > 0 {
						ringOcc += math.Min(diff*2.4, 1.0)
					}
				}
				occ += weights[ri] * (ringOcc / 8.0)
			}
			cavityAO := tpntcClamp01(1.0 - occ*0.85)
			ao := tpntcClamp01(cavityAO * lipAOBuf[rowOff+x])
			sumAO += ao

			b := tpntcToByte(ao)
			off := dst.PixOffset(x, y)
			dst.Pix[off+0] = b
			dst.Pix[off+1] = b
			dst.Pix[off+2] = b
			dst.Pix[off+3] = 255
		}
	}
	return sumAO / float64(w*h)
}

func tpntcSeamlessMetric(img *image.NRGBA) float64 {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var lrSum, tbSum float64
	for y := 0; y < h; y++ {
		o0 := img.PixOffset(0, y)
		o1 := img.PixOffset(w-1, y)
		lrSum += (math.Abs(float64(img.Pix[o0])-float64(img.Pix[o1])) +
			math.Abs(float64(img.Pix[o0+1])-float64(img.Pix[o1+1])) +
			math.Abs(float64(img.Pix[o0+2])-float64(img.Pix[o1+2]))) / (3.0 * 255.0)
	}
	for x := 0; x < w; x++ {
		o0 := img.PixOffset(x, 0)
		o1 := img.PixOffset(x, h-1)
		tbSum += (math.Abs(float64(img.Pix[o0])-float64(img.Pix[o1])) +
			math.Abs(float64(img.Pix[o0+1])-float64(img.Pix[o1+1])) +
			math.Abs(float64(img.Pix[o0+2])-float64(img.Pix[o1+2]))) / (3.0 * 255.0)
	}
	return 0.5 * (lrSum/float64(h) + tbSum/float64(w))
}

// Periodic noise and math utilities.

func tpntcSplitMix64(x uint64) uint64 {
	x += 0x9E3779B97F4A7C15
	x = (x ^ (x >> 30)) * 0xBF58476D1CE4E5B9
	x = (x ^ (x >> 27)) * 0x94D049BB133111EB
	return x ^ (x >> 31)
}

func tpntcHash2(ix, iy int, seed uint64) uint64 {
	h := seed ^ (uint64(uint32(ix)) * 0x9E3779B185EBCA87) ^ (uint64(uint32(iy)) * 0xC2B2AE3D27D4EB4F)
	return tpntcSplitMix64(h)
}

func tpntcHashUintToFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tpntcModInt(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tpntcAbsInt(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

func tpntcFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tpntcValueNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := tpntcFade(fx - float64(ix))
	ty := tpntcFade(fy - float64(iy))

	x0 := tpntcModInt(ix, px)
	x1 := tpntcModInt(ix+1, px)
	y0 := tpntcModInt(iy, py)
	y1 := tpntcModInt(iy+1, py)

	v00 := tpntcHashUintToFloat(tpntcHash2(x0, y0, seed))
	v10 := tpntcHashUintToFloat(tpntcHash2(x1, y0, seed))
	v01 := tpntcHashUintToFloat(tpntcHash2(x0, y1, seed))
	v11 := tpntcHashUintToFloat(tpntcHash2(x1, y1, seed))

	nx0 := tpntcLerp(v00, v10, tx)
	nx1 := tpntcLerp(v01, v11, tx)
	return tpntcLerp(nx0, nx1, ty)
}

func tpntcFBM(u, v float64, px, py, octaves, lacunarity int, gain float64, seed uint64) float64 {
	var sum, norm float64
	amp := 1.0
	curPX := px
	curPY := py
	for i := 0; i < octaves; i++ {
		sum += amp * tpntcValueNoise(u, v, curPX, curPY, seed+uint64(i)*0x9E37)
		norm += amp
		amp *= gain
		curPX *= lacunarity
		curPY *= lacunarity
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tpntcRidgedFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 1.0
	curPX := px
	curPY := py
	for i := 0; i < octaves; i++ {
		n := tpntcValueNoise(u, v, curPX, curPY, seed+uint64(i)*0x7F4A)
		r := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * r * r
		norm += amp
		amp *= 0.5
		curPX *= 2
		curPY *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tpntcVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2, edgeDist float64, cellID uint64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))

	d1 := 1e9
	d2 := 1e9
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ix + dx
			cy := iy + dy
			wx := tpntcModInt(cx, px)
			wy := tpntcModInt(cy, py)
			h := tpntcHash2(wx, wy, seed)
			ox := 0.5 + jitter*(tpntcHashUintToFloat(h)-0.5)
			oy := 0.5 + jitter*(tpntcHashUintToFloat(tpntcSplitMix64(h^0xA5A5))-0.5)
			pxPos := float64(cx) + ox
			pyPos := float64(cy) + oy
			ddx := pxPos - fx
			ddy := pyPos - fy
			dist := math.Sqrt(ddx*ddx + ddy*ddy)
			if dist < d1 {
				d2 = d1
				d1 = dist
				cellID = h
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return d1, d2, d2 - d1, cellID
}

func tpntcDomainWarp(u, v float64, px, py int, amp float64, seed uint64) (float64, float64) {
	dx := tpntcFBM(u, v, px, py, 2, 2, 0.5, seed^0x1357) - 0.5
	dy := tpntcFBM(u, v, px, py, 2, 2, 0.5, seed^0x2468) - 0.5
	wu := u + amp*dx
	wv := v + amp*dy
	wu -= math.Floor(wu)
	wv -= math.Floor(wv)
	return wu, wv
}

func tpntcLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tpntcMixRGB(a, b tpntcRGB, t float64) tpntcRGB {
	t = tpntcClamp01(t)
	return tpntcRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tpntcScaleRGB(c tpntcRGB, s float64) tpntcRGB {
	return tpntcRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tpntcSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tpntcClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tpntcClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tpntcToByte(v float64) uint8 {
	c := tpntcClamp01(v)
	return uint8(math.Round(c * 255.0))
}

func tpntcRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
