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
	"strconv"
	"strings"
)

const (
	trdclDefaultSize   = 512
	trdclMinSize       = 16
	trdclMaxSize       = 4096
	trdclDefaultStyle  = "laterite"
	trdclDefaultRepeat = 2
	trdclMinRepeat     = 1
	trdclMaxRepeat     = 16
	trdclDefaultWear   = 0.35
	trdclMinWear       = 0.0
	trdclMaxWear       = 1.0
	trdclDefaultSeed   = int64(42)
)

var trdclStyles = []string{"laterite", "terracotta", "canyon"}

// trdclVariant is the generator kiln gen tex redclay ran before it was merged into dirt: these values draw what it drew, with the defaults and ranges it had.
var trdclVariant = clikit.Variant{Command: &clikit.Command{Define: trdclDefine, Out: clikit.OutMaps}, Values: trdclStyles}

type trdclOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type trdclReport struct {
	OutDir         string  `json:"outDir"`
	Albedo         string  `json:"albedo"`
	Normal         string  `json:"normal"`
	Roughness      string  `json:"roughness"`
	AO             string  `json:"ao"`
	Height         string  `json:"height"`
	Size           int     `json:"size,omitempty"`
	Resolution     [2]int  `json:"resolution"`
	Style          string  `json:"style"`
	Repeat         int     `json:"repeat"`
	Tint           string  `json:"tint,omitempty"`
	Wear           float64 `json:"wear"`
	Seed           int64   `json:"seed"`
	MeanLuminance  float64 `json:"meanLuminance"`
	ContrastStdDev float64 `json:"contrastStdDev"`
	MeanHeight     float64 `json:"meanHeight"`
	MeanRoughness  float64 `json:"meanRoughness"`
	MeanAO         float64 `json:"meanAO"`
	SeamDiff       float64 `json:"seamDiff"`
}

type trdclResult struct {
	clikit.Result
	trdclReport
}

type trdclRGB struct {
	r, g, b float64
}

type trdclSample struct {
	albedo    trdclRGB
	height    float64
	roughness float64
	aoBias    float64
}

type trdclMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    trdclReport
}

func trdclDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&styleStr, "style", trdclDefaultStyle, "red clay terrain `style` ("+strings.Join(trdclStyles, ", ")+")")
	size := clikit.SizeVar(fs, trdclDefaultSize, trdclMinSize, trdclMaxSize)
	fs.IntVar(&repeat, "repeat", trdclDefaultRepeat, fmt.Sprintf("periodic pattern `repeat` count per tile (%d..%d)", trdclMinRepeat, trdclMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional base clay `#RRGGBB` hex color tint override")
	fs.Float64Var(&wear, "wear", trdclDefaultWear, fmt.Sprintf("weathering, desiccation cracking, and dust `wear` (%g..%g)", trdclMinWear, trdclMaxWear))
	fs.Int64Var(&seed, "seed", trdclDefaultSeed, "deterministic integer `seed` for mineral, crack, and pebble variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex dirt takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex dirt requires -o <folder or albedo.png>")
		}

		style, err := trdclParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := trdclCheckIntRange("repeat", repeat, trdclMinRepeat, trdclMaxRepeat); err != nil {
			return err
		}
		if err := trdclCheckFloatRange("wear", wear, trdclMinWear, trdclMaxWear); err != nil {
			return err
		}

		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := trdclParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := trdclOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := trdclGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := trdclResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texdirt"},
			trdclReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func trdclParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case "laterite", "terracotta", "canyon":
		return v, nil
	default:
		return "", fmt.Errorf("expected laterite, terracotta, or canyon, got %q", s)
	}
}

func trdclCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func trdclCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func trdclParseHexColor(s string) (trdclRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return trdclRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return trdclRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return trdclRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func trdclGenerateFiles(opts trdclOptions) (trdclReport, error) {
	maps, err := trdclSynthesize(opts)
	if err != nil {
		return trdclReport{}, err
	}

	if err := os.MkdirAll(clikit.MapDir(opts.OutDir), 0o755); err != nil {
		return trdclReport{}, fmt.Errorf("create output directory %s: %w", clikit.MapDir(opts.OutDir), err)
	}

	albedoPath := clikit.MapPath(opts.OutDir, "albedo")
	normalPath := clikit.MapPath(opts.OutDir, "normal")
	roughnessPath := clikit.MapPath(opts.OutDir, "roughness")
	aoPath := clikit.MapPath(opts.OutDir, "ao")
	heightPath := clikit.MapPath(opts.OutDir, "height")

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
	for _, item := range files {
		if err := trdclWritePNG(item.path, item.img); err != nil {
			return trdclReport{}, err
		}
	}

	rep := maps.report
	rep.OutDir = clikit.MapDir(opts.OutDir)
	rep.Albedo = albedoPath
	rep.Normal = normalPath
	rep.Roughness = roughnessPath
	rep.AO = aoPath
	rep.Height = heightPath
	return rep, nil
}

func trdclWritePNG(path string, img *image.NRGBA) error {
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

func trdclSynthesize(opts trdclOptions) (*trdclMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	hasTint := false
	var tintColor trdclRGB
	if opts.Tint != "" {
		c, err := trdclParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintColor = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0xBF58476D1CE4E5B9

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)
	albedoBuf := make([]trdclRGB, total)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	var sumLuma, sumLumaSq, sumHeight, sumRough float64

	for y := 0; y < h; y++ {
		v := float64(y) * invH
		row := y * w
		for x := 0; x < w; x++ {
			u := float64(x) * invW
			var s trdclSample
			switch opts.Style {
			case "laterite":
				s = trdclEvalLaterite(u, v, opts.Repeat, opts.Wear, seedBase, hasTint, tintColor)
			case "terracotta":
				s = trdclEvalTerracotta(u, v, opts.Repeat, opts.Wear, seedBase, hasTint, tintColor)
			case "canyon":
				s = trdclEvalCanyon(u, v, opts.Repeat, opts.Wear, seedBase, hasTint, tintColor)
			default:
				return nil, fmt.Errorf("unsupported style %q", opts.Style)
			}

			idx := row + x
			c := trdclRGB{
				r: trdclClamp01(s.albedo.r),
				g: trdclClamp01(s.albedo.g),
				b: trdclClamp01(s.albedo.b),
			}
			hv := trdclClamp01(s.height)
			rv := trdclClamp01(s.roughness)

			albedoBuf[idx] = c
			heightBuf[idx] = hv
			roughBuf[idx] = rv
			aoBiasBuf[idx] = trdclClamp01(s.aoBias)

			luma := 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += hv
			sumRough += rv
		}
	}

	rect := image.Rect(0, 0, w, h)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	// Style-specific normal relief strength scaled gently with resolution.
	styleNorm := 3.4
	switch opts.Style {
	case "canyon":
		styleNorm = 4.6
	case "terracotta":
		styleNorm = 3.0
	}
	// Each axis spans one tile, so the slope and the AO ring offsets scale with that axis's side.
	normStrengthX := trdclClamp(styleNorm*(float64(w)/256.0), 1.4, 14.0)
	normStrengthY := trdclClamp(styleNorm*(float64(h)/256.0), 1.4, 14.0)

	aoStep1X, aoStep1Y := max(1, w/64), max(1, h/64)
	aoStep2X, aoStep2Y := max(2, w/24), max(2, h/24)
	var sumAO float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		row := y * w
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := row + x

			c := albedoBuf[idx]
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: trdclToByte(c.r),
				G: trdclToByte(c.g),
				B: trdclToByte(c.b),
				A: 255,
			})

			hv := heightBuf[idx]
			rv := roughBuf[idx]
			trdclSetGray(heightImg, x, y, hv)
			trdclSetGray(roughImg, x, y, rv)

			// Toroidal 3x3 Sobel normal map (OpenGL +Y up).
			hTL := heightBuf[ym*w+xm]
			hT := heightBuf[ym*w+x]
			hTR := heightBuf[ym*w+xp]
			hL := heightBuf[row+xm]
			hR := heightBuf[row+xp]
			hBL := heightBuf[yp*w+xm]
			hB := heightBuf[yp*w+x]
			hBR := heightBuf[yp*w+xp]

			dx := ((hTR + 2.0*hR + hBR) - (hTL + 2.0*hL + hBL)) * 0.125
			dy := ((hBL + 2.0*hB + hBR) - (hTL + 2.0*hT + hTR)) * 0.125

			nx := -dx * normStrengthX
			ny := dy * normStrengthY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: trdclToByte(nx*invLen*0.5 + 0.5),
				G: trdclToByte(ny*invLen*0.5 + 0.5),
				B: trdclToByte(nz*invLen*0.5 + 0.5),
				A: 255,
			})

			// Two-ring toroidal horizon occlusion combined with analytical crack/pit AO.
			occ := 0.0
			for _, step := range [2][2]int{{aoStep1X, aoStep1Y}, {aoStep2X, aoStep2Y}} {
				axm := (x - step[0] + w) % w
				axp := (x + step[0]) % w
				aym := (y - step[1] + h) % h
				ayp := (y + step[1]) % h

				ring := (heightBuf[row+axm] + heightBuf[row+axp] +
					heightBuf[aym*w+x] + heightBuf[ayp*w+x] +
					heightBuf[aym*w+axm] + heightBuf[aym*w+axp] +
					heightBuf[ayp*w+axm] + heightBuf[ayp*w+axp]) * 0.125
				if diff := ring - hv; diff > 0 {
					occ += diff
				}
			}

			aoVal := trdclClamp(1.0-occ*1.75-aoBiasBuf[idx]*0.55, 0.14, 1.0)
			sumAO += aoVal
			trdclSetGray(aoImg, x, y, aoVal)
		}
	}

	invN := 1.0 / float64(total)
	meanLuma := sumLuma * invN
	variance := math.Max(0, sumLumaSq*invN-meanLuma*meanLuma)
	seamDiff := trdclComputeSeamDiff(albedoBuf, w, h)

	rep := trdclReport{
		Resolution:     [2]int{w, h},
		Style:          opts.Style,
		Repeat:         opts.Repeat,
		Tint:           opts.Tint,
		Wear:           opts.Wear,
		Seed:           opts.Seed,
		MeanLuminance:  trdclRound4(meanLuma),
		ContrastStdDev: trdclRound4(math.Sqrt(variance)),
		MeanHeight:     trdclRound4(sumHeight * invN),
		MeanRoughness:  trdclRound4(sumRough * invN),
		MeanAO:         trdclRound4(sumAO * invN),
		SeamDiff:       trdclRound4(seamDiff),
	}
	if w == h {
		rep.Size = w
	}

	return &trdclMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    rep,
	}, nil
}

// trdclEvalLaterite synthesizes iron-rich tropical red clay with pebble inclusions,
// fine desiccated surface checks, and ochre mineral streaks.
func trdclEvalLaterite(u, v float64, repeat int, wear float64, seed uint64, hasTint bool, tint trdclRGB) trdclSample {
	r := repeat
	wu, wv := trdclWarpUV(u, v, 2*r, 0.045, seed^0x101)

	// Undulating tropical laterite soil mounds and compacted clods.
	macro := trdclPeriodicFBM(wu, wv, 2*r, 2*r, 4, seed^0x111)
	clods := trdclPeriodicFBM(wu, wv, 5*r, 5*r, 4, seed^0x122)
	micro := trdclPeriodicFBM(u, v, 24*r, 24*r, 3, seed^0x133)

	// Anisotropic ochre mineral streaks leached through iron-rich clay.
	su, sv := trdclWarpUV(u, v, 3*r, 0.055, seed^0x144)
	streakField := trdclPeriodicFBM(su, sv, 2*r, 6*r, 4, seed^0x155)
	ochreStreak := trdclSmoothstep(0.56-0.12*wear, 0.84-0.08*wear, streakField)

	// Fine desiccated drying checks via warped periodic Voronoi cell edges.
	cu, cv := trdclWarpUV(u, v, 4*r, 0.025, seed^0x166)
	_, _, edgeDist, cellID := trdclPeriodicVoronoi(cu, cv, 6*r, 6*r, 0.85, seed^0x177)
	crackWidth := 0.045 + 0.055*wear
	crackMask := (1.0 - trdclSmoothstep(0.0, crackWidth, edgeDist)) * (0.30 + 0.70*wear)

	// Embedded rounded ironstone & quartzite pebbles at two scales.
	p1F1, _, _, p1ID := trdclPeriodicVoronoi(u, v, 5*r, 5*r, 0.80, seed^0x188)
	p2F1, _, _, p2ID := trdclPeriodicVoronoi(u, v, 10*r, 10*r, 0.85, seed^0x199)

	pebbleMask := 0.0
	pebbleHeight := 0.0
	pebbleCollar := 0.0
	pebbleTone := 0.5

	if p1ID > 0.64 {
		rad := 0.16 + 0.12*((p1ID-0.64)/0.36)
		if p1F1 < rad {
			t := p1F1 / rad
			dome := math.Sqrt(math.Max(0, 1.0-t*t))
			pebbleMask = trdclSmoothstep(rad, rad*0.72, p1F1)
			pebbleHeight = dome * 0.24
			pebbleTone = trdclHash1D(uint64(p1ID*10000), seed^0x1AA)
		} else if p1F1 < rad*1.32 {
			pebbleCollar = (1.0 - trdclSmoothstep(rad, rad*1.32, p1F1)) * 0.45
		}
	}
	if p2ID > 0.68 {
		rad := 0.15 + 0.10*((p2ID-0.68)/0.32)
		if p2F1 < rad {
			t := p2F1 / rad
			dome := math.Sqrt(math.Max(0, 1.0-t*t))
			m2 := trdclSmoothstep(rad, rad*0.70, p2F1)
			if m2 > pebbleMask {
				pebbleMask = m2
				pebbleHeight = math.Max(pebbleHeight, dome*0.16)
				pebbleTone = trdclHash1D(uint64(p2ID*10000), seed^0x1BB)
			}
		} else if p2F1 < rad*1.28 {
			pebbleCollar = math.Max(pebbleCollar, (1.0-trdclSmoothstep(rad, rad*1.28, p2F1))*0.32)
		}
	}

	// Suppress cracks directly over solid pebbles.
	crackMask *= 1.0 - pebbleMask*0.85

	// Iron-rich hematite laterite palette.
	deepLaterite := trdclRGB{0.40, 0.14, 0.09}
	midLaterite := trdclRGB{0.62, 0.24, 0.15}
	brightLaterite := trdclRGB{0.73, 0.33, 0.20}
	ochreCol := trdclRGB{0.78, 0.50, 0.22}
	crackCol := trdclRGB{0.20, 0.07, 0.05}

	clayTone := trdclClamp01(macro*0.50 + clods*0.35 + (cellID-0.5)*0.12 + (micro-0.5)*0.12)
	var baseCol trdclRGB
	if clayTone < 0.5 {
		baseCol = trdclLerpRGB(deepLaterite, midLaterite, clayTone*2.0)
	} else {
		baseCol = trdclLerpRGB(midLaterite, brightLaterite, (clayTone-0.5)*2.0)
	}
	if hasTint {
		baseCol = trdclApplyTint(baseCol, tint, 0.65)
	}

	// Blend ochre mineral streaks.
	col := trdclLerpRGB(baseCol, ochreCol, ochreStreak*0.58)

	// Blend pebbles (dark ferric ironstone to pale quartz/chert grit).
	darkPebble := trdclRGB{0.31, 0.22, 0.18}
	palePebble := trdclRGB{0.69, 0.58, 0.47}
	pebbleCol := trdclLerpRGB(darkPebble, palePebble, pebbleTone)
	pebbleCol = trdclLerpRGB(pebbleCol, baseCol, 0.22) // clay dust coating
	col = trdclLerpRGB(col, pebbleCol, pebbleMask)

	// Darken pebble contact collars and desiccated cracks.
	col = trdclLerpRGB(col, deepLaterite, pebbleCollar*0.45)
	col = trdclLerpRGB(col, crackCol, crackMask*0.78)

	// Fine dusty desiccation bloom along crust edges at higher wear.
	dust := trdclSmoothstep(0.55, 0.90, clods*0.6+micro*0.4) * wear * 0.25 * (1.0 - pebbleMask)
	col = trdclLerpRGB(col, trdclRGB{0.79, 0.54, 0.39}, dust)

	height := 0.44 + (macro-0.5)*0.24 + (clods-0.5)*0.16 + (micro-0.5)*0.05
	height += pebbleHeight - pebbleCollar*0.04 - crackMask*0.24

	roughness := 0.87 + (micro-0.5)*0.07 + crackMask*0.10 + dust*0.08 - pebbleMask*0.24
	aoBias := crackMask*0.72 + pebbleCollar*0.35

	return trdclSample{
		albedo:    col,
		height:    height,
		roughness: trdclClamp(roughness, 0.48, 0.98),
		aoBias:    trdclClamp01(aoBias),
	}
}

// trdclEvalTerracotta synthesizes sun-baked dry terracotta clay soil with
// stratified sediment bands and dusty micro-pits.
func trdclEvalTerracotta(u, v float64, repeat int, wear float64, seed uint64, hasTint bool, tint trdclRGB) trdclSample {
	r := repeat
	// Gentle horizontal bedding warp for stratified sediment layers.
	bedWarp := (trdclPeriodicFBM(u, v, 2*r, 2*r, 4, seed^0x201) - 0.5) * 0.14
	fineWarp := (trdclPeriodicFBM(u, v, 6*r, 6*r, 3, seed^0x212) - 0.5) * 0.035
	vBand := v + bedWarp + fineWarp

	// Multi-harmonic periodic sedimentary bands.
	band1 := 0.5 + 0.5*math.Sin(2.0*math.Pi*vBand*float64(3*r))
	band2 := 0.5 + 0.5*math.Sin(2.0*math.Pi*vBand*float64(7*r)+1.3)
	band3 := 0.5 + 0.5*math.Cos(2.0*math.Pi*vBand*float64(13*r)+0.7)
	strata := trdclClamp01(0.55*band1 + 0.30*band2 + 0.15*band3)

	macro := trdclPeriodicFBM(u, v, 3*r, 3*r, 4, seed^0x223)
	micro := trdclPeriodicFBM(u, v, 28*r, 28*r, 3, seed^0x234)

	// Sun-baked crust plates with shallow drying seams.
	cu, cv := trdclWarpUV(u, v, 3*r, 0.028, seed^0x245)
	_, _, crustEdge, crustID := trdclPeriodicVoronoi(cu, cv, 4*r, 4*r, 0.80, seed^0x256)
	seamMask := (1.0 - trdclSmoothstep(0.0, 0.04+0.05*wear, crustEdge)) * (0.20 + 0.80*wear)

	// Dusty micro-pits across two high-frequency periodic Voronoi layers.
	pit1F1, _, _, pit1ID := trdclPeriodicVoronoi(u, v, 14*r, 14*r, 0.90, seed^0x267)
	pit2F1, _, _, pit2ID := trdclPeriodicVoronoi(u, v, 24*r, 24*r, 0.90, seed^0x278)

	pitDepth := 0.0
	if pit1ID > 0.52-0.18*wear {
		rad := 0.14 + 0.08*wear
		if pit1F1 < rad {
			t := 1.0 - pit1F1/rad
			pitDepth = math.Max(pitDepth, t*t*0.85)
		}
	}
	if pit2ID > 0.56-0.15*wear {
		rad := 0.13 + 0.07*wear
		if pit2F1 < rad {
			t := 1.0 - pit2F1/rad
			pitDepth = math.Max(pitDepth, t*t*0.60)
		}
	}

	// Sun-baked terracotta soil palette.
	kilnDark := trdclRGB{0.56, 0.25, 0.16}
	terracottaMid := trdclRGB{0.76, 0.40, 0.26}
	salmonBand := trdclRGB{0.85, 0.55, 0.39}
	dustBuff := trdclRGB{0.88, 0.72, 0.58}
	seamDark := trdclRGB{0.34, 0.15, 0.10}

	var baseCol trdclRGB
	if strata < 0.5 {
		baseCol = trdclLerpRGB(kilnDark, terracottaMid, strata*2.0)
	} else {
		baseCol = trdclLerpRGB(terracottaMid, salmonBand, (strata-0.5)*2.0)
	}
	// Subtle crust-plate tonal variation.
	plateShift := (crustID - 0.5) * 0.08
	baseCol.r = trdclClamp01(baseCol.r + plateShift + (macro-0.5)*0.07)
	baseCol.g = trdclClamp01(baseCol.g + plateShift*0.8 + (macro-0.5)*0.05)
	baseCol.b = trdclClamp01(baseCol.b + plateShift*0.6 + (macro-0.5)*0.04)

	if hasTint {
		baseCol = trdclApplyTint(baseCol, tint, 0.65)
	}

	// Powdery dust settling in recessed sediment troughs and micro-pits.
	dustMask := trdclClamp01(((1.0-strata)*0.45+pitDepth*0.65+micro*0.25)*(0.25+0.75*wear) - 0.15)
	col := trdclLerpRGB(baseCol, dustBuff, dustMask*0.52)

	// Darken micro-pit rims and sun-baked drying seams.
	col = trdclLerpRGB(col, seamDark, seamMask*0.65)
	col = trdclLerpRGB(col, kilnDark, pitDepth*0.30)

	height := 0.50 + (strata-0.5)*0.22 + (macro-0.5)*0.16 + (micro-0.5)*0.045
	height -= pitDepth*0.22 + seamMask*0.18

	roughness := 0.84 + (micro-0.5)*0.06 + dustMask*0.10 + pitDepth*0.08 + seamMask*0.06 - strata*0.05
	aoBias := seamMask*0.55 + pitDepth*0.48

	return trdclSample{
		albedo:    col,
		height:    height,
		roughness: trdclClamp(roughness, 0.68, 0.98),
		aoBias:    trdclClamp01(aoBias),
	}
}

// trdclEvalCanyon synthesizes eroded red-rock canyon clay with wind-carved ridges,
// alkali dust crevices, and sandstone grit.
func trdclEvalCanyon(u, v float64, repeat int, wear float64, seed uint64, hasTint bool, tint trdclRGB) trdclSample {
	r := repeat
	// Wind-swept horizontal/diagonal domain warp for canyon yardangs & ledges.
	wu, wv := trdclWarpUV(u, v, 2*r, 0.06, seed^0x301)

	// Anisotropic ridged multifractal for sharp wind-carved canyon ridges.
	ridgeMain := trdclPeriodicRidgedFBM(wu, wv, 1*r, 4*r, 5, seed^0x311)
	ridgeSub := trdclPeriodicRidgedFBM(wu, wv, 2*r, 8*r, 4, seed^0x322)
	strataWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*(wv*float64(4*r)+ridgeMain*0.55))

	// Sandstone grit and coarse quartz grains.
	gritCoarse := trdclPeriodicFBM(u, v, 18*r, 18*r, 3, seed^0x333)
	gritFine := trdclPeriodicValueNoise(u, v, 40*r, 40*r, seed^0x344)

	// Eroded rock fractures & undercut pockets.
	_, _, fracEdge, _ := trdclPeriodicVoronoi(wu, wv, 4*r, 6*r, 0.85, seed^0x355)
	fracture := (1.0 - trdclSmoothstep(0.0, 0.05+0.04*wear, fracEdge)) * (0.25 + 0.75*wear)

	// Combined wind-carved ridge elevation.
	ridgeElev := trdclClamp01(ridgeMain*0.62 + ridgeSub*0.26 + strataWave*0.12)
	creviceMask := trdclClamp01((1.0 - trdclSmoothstep(0.18, 0.56, ridgeElev)) + fracture*0.55)

	// Alkali / caliche pale dust pooling in canyon troughs and crevices.
	dustNoise := trdclPeriodicFBM(u, v, 6*r, 6*r, 3, seed^0x366)
	alkaliMask := trdclClamp01(creviceMask * (0.35 + 0.65*dustNoise) * (0.28 + 0.72*wear))

	// Red-rock badlands / canyon palette.
	shadowRock := trdclRGB{0.44, 0.16, 0.10}
	canyonRed := trdclRGB{0.67, 0.27, 0.16}
	sandstoneOchre := trdclRGB{0.81, 0.45, 0.25}
	alkaliDust := trdclRGB{0.86, 0.79, 0.70}
	gritSpark := trdclRGB{0.90, 0.67, 0.48}

	var rockCol trdclRGB
	rockTone := trdclClamp01(ridgeElev*0.65 + strataWave*0.35)
	if rockTone < 0.5 {
		rockCol = trdclLerpRGB(shadowRock, canyonRed, rockTone*2.0)
	} else {
		rockCol = trdclLerpRGB(canyonRed, sandstoneOchre, (rockTone-0.5)*2.0)
	}
	if hasTint {
		rockCol = trdclApplyTint(rockCol, tint, 0.65)
	}

	// Sandstone grit speckling across exposed rock faces.
	gritMask := trdclSmoothstep(0.62, 0.92, gritCoarse*0.55+gritFine*0.45) * (1.0 - alkaliMask*0.6)
	col := trdclLerpRGB(rockCol, gritSpark, gritMask*0.42)

	// Blend pale alkali dust in deep wind-carved crevices.
	col = trdclLerpRGB(col, alkaliDust, alkaliMask*0.72)

	// Slight dark undercut shadow along sharp fracture lines.
	col = trdclLerpRGB(col, trdclRGB{0.24, 0.09, 0.06}, fracture*0.45*(1.0-alkaliMask*0.5))

	height := 0.18 + ridgeElev*0.68 + (gritCoarse-0.5)*0.07 + (gritFine-0.5)*0.035 - fracture*0.18

	// Wind-polished ridge crests are slightly less rough; alkali dust troughs are chalky matte.
	roughness := 0.78 - ridgeElev*0.10 + alkaliMask*0.20 + gritMask*0.08 + (gritFine-0.5)*0.06
	aoBias := creviceMask*0.42 + fracture*0.48

	return trdclSample{
		albedo:    col,
		height:    height,
		roughness: trdclClamp(roughness, 0.58, 0.98),
		aoBias:    trdclClamp01(aoBias),
	}
}

func trdclApplyTint(base, tint trdclRGB, strength float64) trdclRGB {
	luma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	// Preserve local shading contrast while shifting chromaticity toward tint.
	scale := trdclClamp(0.45+luma*1.15, 0.25, 1.45)
	tinted := trdclRGB{
		r: trdclClamp01(tint.r * scale),
		g: trdclClamp01(tint.g * scale),
		b: trdclClamp01(tint.b * scale),
	}
	return trdclLerpRGB(base, tinted, strength)
}

// trdclWarpUV applies strictly periodic domain warping on [0, 1)^2.
func trdclWarpUV(u, v float64, freq int, amp float64, seed uint64) (float64, float64) {
	du := (trdclPeriodicFBM(u, v, freq, freq, 3, seed^0x51A) - 0.5) * amp
	dv := (trdclPeriodicFBM(u, v, freq, freq, 3, seed^0x92B) - 0.5) * amp
	return u + du, v + dv
}

func trdclPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	amp := 0.5
	norm := 0.0
	sum := 0.0
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * trdclPeriodicValueNoise(u, v, fx, fy, seed+uint64(i)*0x9E3779B9)
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func trdclPeriodicRidgedFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	amp := 0.5
	norm := 0.0
	sum := 0.0
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		n := trdclPeriodicValueNoise(u, v, fx, fy, seed+uint64(i)*0x7F4A7C15)
		ridge := 1.0 - math.Abs(2.0*n-1.0)
		ridge *= ridge
		sum += amp * ridge
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func trdclPeriodicValueNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := (u - math.Floor(u)) * float64(px)
	y := (v - math.Floor(v)) * float64(py)

	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	sx := fx * fx * fx * (fx*(fx*6.0-15.0) + 10.0)
	sy := fy * fy * fy * (fy*(fy*6.0-15.0) + 10.0)

	x0 := trdclWrapInt(ix, px)
	x1 := trdclWrapInt(ix+1, px)
	y0 := trdclWrapInt(iy, py)
	y1 := trdclWrapInt(iy+1, py)

	v00 := trdclHash2D(x0, y0, seed)
	v10 := trdclHash2D(x1, y0, seed)
	v01 := trdclHash2D(x0, y1, seed)
	v11 := trdclHash2D(x1, y1, seed)

	nx0 := v00 + (v10-v00)*sx
	nx1 := v01 + (v11-v01)*sx
	return nx0 + (nx1-nx0)*sy
}

// trdclPeriodicVoronoi evaluates a seamless toroidal Worley/Voronoi field on [0, 1)^2.
func trdclPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2, edgeDist, cellID float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := (u - math.Floor(u)) * float64(px)
	y := (v - math.Floor(v)) * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))

	best1 := 1e9
	best2 := 1e9
	bestID := 0.0

	for dy := -1; dy <= 1; dy++ {
		ny := iy + dy
		wy := trdclWrapInt(ny, py)
		for dx := -1; dx <= 1; dx++ {
			nx := ix + dx
			wx := trdclWrapInt(nx, px)

			ox := 0.5 + (trdclHash2D(wx, wy, seed^0x3C6EF372)-0.5)*jitter
			oy := 0.5 + (trdclHash2D(wx, wy, seed^0xA54FF53A)-0.5)*jitter

			pxPos := float64(nx) + ox
			pyPos := float64(ny) + oy
			ddx := pxPos - x
			ddy := pyPos - y
			dist := math.Sqrt(ddx*ddx + ddy*ddy)

			if dist < best1 {
				best2 = best1
				best1 = dist
				bestID = trdclHash2D(wx, wy, seed^0x510E527F)
			} else if dist < best2 {
				best2 = dist
			}
		}
	}

	return best1, best2, best2 - best1, bestID
}

func trdclComputeSeamDiff(albedo []trdclRGB, w, h int) float64 {
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	for y := 0; y < h; y++ {
		a := albedo[y*w]
		b := albedo[y*w+(w-1)]
		sum += (math.Abs(a.r-b.r) + math.Abs(a.g-b.g) + math.Abs(a.b-b.b)) / 3.0
	}
	for x := 0; x < w; x++ {
		a := albedo[x]
		b := albedo[(h-1)*w+x]
		sum += (math.Abs(a.r-b.r) + math.Abs(a.g-b.g) + math.Abs(a.b-b.b)) / 3.0
	}
	return sum / float64(w+h)
}

func trdclWrapInt(v, period int) int {
	m := v % period
	if m < 0 {
		m += period
	}
	return m
}

func trdclHash1D(x, seed uint64) float64 {
	h := x*0x9E3779B97F4A7C15 ^ seed
	h = (h ^ (h >> 30)) * 0xBF58476D1CE4E5B9
	h = (h ^ (h >> 27)) * 0x94D049BB133111EB
	h = h ^ (h >> 31)
	return float64(h>>11) * (1.0 / (1 << 53))
}

func trdclHash2D(x, y int, seed uint64) float64 {
	h := uint64(x)*0x9E3779B97F4A7C15 ^ uint64(y)*0xBF58476D1CE4E5B9 ^ seed
	h = (h ^ (h >> 30)) * 0xBF58476D1CE4E5B9
	h = (h ^ (h >> 27)) * 0x94D049BB133111EB
	h = h ^ (h >> 31)
	return float64(h>>11) * (1.0 / (1 << 53))
}

func trdclClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func trdclClamp01(v float64) float64 {
	return trdclClamp(v, 0, 1)
}

func trdclSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := trdclClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func trdclLerpRGB(a, b trdclRGB, t float64) trdclRGB {
	t = trdclClamp01(t)
	return trdclRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func trdclToByte(v float64) uint8 {
	return uint8(math.Round(trdclClamp01(v) * 255.0))
}

func trdclSetGray(img *image.NRGBA, x, y int, v float64) {
	b := trdclToByte(v)
	img.SetNRGBA(x, y, color.NRGBA{R: b, G: b, B: b, A: 255})
}

func trdclRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
