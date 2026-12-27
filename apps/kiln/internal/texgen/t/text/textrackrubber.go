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
	"strconv"
	"strings"
)

const (
	ttrkrDefaultSize   = 512
	ttrkrMinSize       = 16
	ttrkrMaxSize       = 4096
	ttrkrDefaultRepeat = 3
	ttrkrMinRepeat     = 1
	ttrkrMaxRepeat     = 32
	ttrkrDefaultWear   = 0.25
	ttrkrMinWear       = 0.0
	ttrkrMaxWear       = 1.0
	ttrkrDefaultSeed   = int64(42)
)

var ttrkrValidStyles = []string{"olympic", "blue"}

// TextrackrubberGym is the gym floor kiln gen tex trackrubber drew before it became a style of rubbermat, with the defaults and ranges it had.
var TextrackrubberGym = clikit.Variant{Values: []string{"gym-tiles"}, Command: &clikit.Command{Out: clikit.OutMaps, Define: func(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	return ttrkrDefineStyles(a, fs, "rubbermat", []string{"gym-tiles"})
}}}

var TextrackrubberCommand = &clikit.Command{
	Name:    "textrackrubber",
	Summary: "Synthesize seamless procedural running-track rubber PBR maps, the red Olympic track and the cobalt-blue Mondo track; kiln gen tex rubbermat makes gym flooring",
	Define:  ttrkrDefine,
	Out:     clikit.OutMaps,
}

type ttrkrOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type ttrkrReport struct {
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

type ttrkrResult struct {
	clikit.Result
	ttrkrReport
}

type ttrkrRGB struct {
	r, g, b float64
}

type ttrkrMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    ttrkrReport
}

func ttrkrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	return ttrkrDefineStyles(a, fs, "trackrubber", ttrkrValidStyles)
}

// ttrkrDefineStyles is the generator of these styles, the first the default, as kiln gen tex kind has it.
func ttrkrDefineStyles(a *clikit.IO, fs *flag.FlagSet, kind string, styles []string) func(args []string) error {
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
	fs.StringVar(&styleStr, "style", styles[0], "running track `style` ("+strings.Join(styles, ", ")+"); kiln gen tex rubbermat makes gym flooring")
	size := clikit.SizeVar(fs, ttrkrDefaultSize, ttrkrMinSize, ttrkrMaxSize)
	fs.IntVar(&repeat, "repeat", ttrkrDefaultRepeat, fmt.Sprintf("running lanes or interlocking gym tile `repeats` per tile (%d..%d)", ttrkrMinRepeat, ttrkrMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional base rubber tint `#RRGGBB` hex color override")
	fs.Float64Var(&wear, "wear", ttrkrDefaultWear, fmt.Sprintf("spike scuffs, chalk dust, and lane wear `intensity` (%g..%g)", ttrkrMinWear, ttrkrMaxWear))
	fs.Int64Var(&seed, "seed", ttrkrDefaultSeed, "deterministic integer `seed` for granules, speckles, and wear")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex %s takes no positional arguments, got %d", kind, len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex %s requires -o <folder or albedo.png>", kind)
		}

		style, err := ttrkrParseStyle(styleStr, styles)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := ttrkrCheckIntRange("repeat", repeat, ttrkrMinRepeat, ttrkrMaxRepeat); err != nil {
			return err
		}
		if err := ttrkrCheckFloatRange("wear", wear, ttrkrMinWear, ttrkrMaxWear); err != nil {
			return err
		}

		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := ttrkrParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := ttrkrOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := ttrkrGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := ttrkrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "tex" + kind},
			ttrkrReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func ttrkrParseStyle(s string, styles []string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	for _, valid := range styles {
		if v == valid {
			return v, nil
		}
	}
	if v == "gym" {
		return "", fmt.Errorf("expected %s, got %q; the gym floor is kiln gen tex rubbermat -style gym-tiles", strings.Join(styles, ", "), s)
	}
	return "", fmt.Errorf("expected %s, got %q", strings.Join(styles, ", "), s)
}

func ttrkrCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func ttrkrCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func ttrkrParseHexColor(s string) (ttrkrRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return ttrkrRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return ttrkrRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return ttrkrRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func ttrkrGenerateFiles(opts ttrkrOptions) (ttrkrReport, error) {
	maps, err := ttrkrSynthesize(opts)
	if err != nil {
		return ttrkrReport{}, err
	}

	if err := os.MkdirAll(clikit.MapDir(opts.OutDir), 0o755); err != nil {
		return ttrkrReport{}, fmt.Errorf("create output directory %s: %w", clikit.MapDir(opts.OutDir), err)
	}

	albedoPath := clikit.MapPath(opts.OutDir, "albedo")
	normalPath := clikit.MapPath(opts.OutDir, "normal")
	roughPath := clikit.MapPath(opts.OutDir, "roughness")
	aoPath := clikit.MapPath(opts.OutDir, "ao")
	heightPath := clikit.MapPath(opts.OutDir, "height")

	files := []struct {
		path string
		img  *image.NRGBA
	}{
		{albedoPath, maps.albedo},
		{normalPath, maps.normal},
		{roughPath, maps.roughness},
		{aoPath, maps.ao},
		{heightPath, maps.height},
	}
	for _, f := range files {
		if err := ttrkrWritePNG(f.path, f.img); err != nil {
			return ttrkrReport{}, err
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

func ttrkrWritePNG(path string, img image.Image) error {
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

func ttrkrSynthesize(opts ttrkrOptions) (*ttrkrMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	hasTint := false
	var tintCol ttrkrRGB
	if opts.Tint != "" {
		c, err := ttrkrParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintCol = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0x517CC1B727220A95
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

	repF := float64(opts.Repeat)
	wear := opts.Wear

	// Periodic granule/cell frequencies scaled cleanly with repeat.
	coarseFreq := max(6, opts.Repeat*4)
	granuleFreq1 := max(24, opts.Repeat*14)
	granuleFreq2 := max(48, opts.Repeat*28)
	hexCols := max(16, opts.Repeat*10)
	hexRows := max(16, opts.Repeat*10)
	if hexRows%2 != 0 {
		hexRows++
	}

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			idx := y*w + x

			macroNoise := ttrkrTileFBM(u, v, coarseFreq, coarseFreq, 3, seedBase^0x101)
			detailNoise := ttrkrTileFBM(u, v, granuleFreq1, granuleFreq1, 3, seedBase^0x202)
			microNoise := ttrkrTileFBM(u, v, granuleFreq2, granuleFreq2, 2, seedBase^0x303)

			var col ttrkrRGB
			var hVal, rough, aoBias float64

			switch opts.Style {
			case "olympic":
				col, hVal, rough, aoBias = ttrkrEvalOlympic(
					u, v, repF, wear, hasTint, tintCol,
					granuleFreq1, granuleFreq2,
					macroNoise, detailNoise, microNoise, seedBase,
				)
			case "blue":
				col, hVal, rough, aoBias = ttrkrEvalBlue(
					u, v, repF, wear, hasTint, tintCol,
					hexCols, hexRows, granuleFreq1,
					macroNoise, detailNoise, microNoise, seedBase,
				)
			case "gym-tiles":
				col, hVal, rough, aoBias = ttrkrEvalGym(
					u, v, opts.Repeat, wear, hasTint, tintCol,
					granuleFreq1, granuleFreq2,
					macroNoise, detailNoise, microNoise, seedBase,
				)
			default:
				return nil, fmt.Errorf("unsupported style %q", opts.Style)
			}

			hVal = ttrkrClamp01(hVal)
			rough = ttrkrClamp01(rough)
			aoBias = ttrkrClamp(aoBias, 0, 0.85)

			heightBuf[idx] = hVal
			roughBuf[idx] = rough
			aoBiasBuf[idx] = aoBias

			rC := ttrkrClamp01(col.r)
			gC := ttrkrClamp01(col.g)
			bC := ttrkrClamp01(col.b)
			luma := 0.2126*rC + 0.7152*gC + 0.0722*bC
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += hVal
			sumRough += rough

			off := albedoImg.PixOffset(x, y)
			albedoImg.Pix[off] = ttrkrToByte(rC)
			albedoImg.Pix[off+1] = ttrkrToByte(gC)
			albedoImg.Pix[off+2] = ttrkrToByte(bC)
			albedoImg.Pix[off+3] = 255
		}
	}

	// Derive strictly seamless toroidal tangent-space normals via 3x3 Sobel filter.
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	baseNormStr := 2.4
	switch opts.Style {
	case "blue":
		baseNormStr = 2.8
	case "gym-tiles":
		baseNormStr = 3.0
	}
	// Each axis spans one tile, so its slope scales with its own side.
	normStrX := ttrkrClamp(baseNormStr*(float64(w)/256.0), 1.0, 9.0)
	normStrY := ttrkrClamp(baseNormStr*(float64(h)/256.0), 1.0, 9.0)

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			tl := heightBuf[ym*w+xm]
			tc := heightBuf[ym*w+x]
			tr := heightBuf[ym*w+xp]
			ml := heightBuf[y*w+xm]
			mr := heightBuf[y*w+xp]
			bl := heightBuf[yp*w+xm]
			bc := heightBuf[yp*w+x]
			br := heightBuf[yp*w+xp]

			dx := ((tr + 2.0*mr + br) - (tl + 2.0*ml + bl)) * 0.25
			dy := ((bl + 2.0*bc + br) - (tl + 2.0*tc + tr)) * 0.25

			nx := -dx * normStrX
			ny := -dy * normStrY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)

			off := normalImg.PixOffset(x, y)
			normalImg.Pix[off] = ttrkrToByte(nx*invLen*0.5 + 0.5)
			normalImg.Pix[off+1] = ttrkrToByte(ny*invLen*0.5 + 0.5)
			normalImg.Pix[off+2] = ttrkrToByte(nz*invLen*0.5 + 0.5)
			normalImg.Pix[off+3] = 255
		}
	}

	// Derive strictly seamless toroidal AO, roughness, and height maps.
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	aoStep1 := max(1, min(w, h)/64)
	aoStep2 := max(2, min(w, h)/24)
	var sumAO float64

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			hc := heightBuf[idx]

			occ := 0.0
			for _, step := range [2]int{aoStep1, aoStep2} {
				xm := (x - step + w) % w
				xp := (x + step) % w
				ym := (y - step + h) % h
				yp := (y + step) % h

				ring := (heightBuf[y*w+xm] + heightBuf[y*w+xp] +
					heightBuf[ym*w+x] + heightBuf[yp*w+x] +
					heightBuf[ym*w+xm] + heightBuf[ym*w+xp] +
					heightBuf[yp*w+xm] + heightBuf[yp*w+xp]) * 0.125
				if diff := ring - hc; diff > 0 {
					occ += diff
				}
			}

			aoVal := ttrkrClamp(1.0-occ*1.65-aoBiasBuf[idx]*0.48, 0.15, 1.0)
			sumAO += aoVal

			ttrkrSetGray(aoImg, x, y, aoVal)
			ttrkrSetGray(roughImg, x, y, roughBuf[idx])
			ttrkrSetGray(heightImg, x, y, hc)
		}
	}

	invN := 1.0 / float64(total)
	meanLuma := sumLuma * invN
	variance := math.Max(0, sumLumaSq*invN-meanLuma*meanLuma)
	seamDiff := ttrkrSeamlessEdgeDiff(albedoImg)

	rep := ttrkrReport{
		Resolution:       [2]int{w, h},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    ttrkrRound4(meanLuma),
		ContrastStdDev:   ttrkrRound4(math.Sqrt(variance)),
		MeanHeight:       ttrkrRound4(sumHeight * invN),
		MeanRoughness:    ttrkrRound4(sumRough * invN),
		MeanAO:           ttrkrRound4(sumAO * invN),
		SeamlessEdgeDiff: ttrkrRound4(seamDiff),
	}
	if w == h {
		rep.Size = w
	}

	return &ttrkrMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    rep,
	}, nil
}

// ttrkrEvalOlympic synthesizes a terracotta-red porous EPDM rubber granule athletics track
// with crisp painted white lane divider stripes, fine pebbled vulcanized grain height, and matte grippy roughness.
func ttrkrEvalOlympic(
	u, v, repF, wear float64,
	hasTint bool, tintCol ttrkrRGB,
	granuleFreq1, granuleFreq2 int,
	macroNoise, detailNoise, microNoise float64,
	seedBase uint64,
) (col ttrkrRGB, height, rough, aoBias float64) {
	// Two-scale periodic EPDM rubber granule pebbles with interstitial pores.
	f1a, edgeA, idA := ttrkrTileVoronoi(u, v, granuleFreq1, granuleFreq1, seedBase^0xA11)
	f1b, edgeB, idB := ttrkrTileVoronoi(u, v, granuleFreq2, granuleFreq2, seedBase^0xA22)

	pebbleA := ttrkrClamp01(1.0 - f1a*1.45)
	pebbleB := ttrkrClamp01(1.0 - f1b*1.55)
	granuleBump := 0.58*pebbleA + 0.42*pebbleB
	poreMask := ttrkrSmoothstep(0.56, 0.92, math.Max(edgeA*0.75+f1a*0.55, edgeB*0.65+f1b*0.45))

	// Base Olympic terracotta-red EPDM palette (or custom tint override).
	base := ttrkrRGB{0.68, 0.25, 0.16}
	if hasTint {
		base = tintCol
	}

	// Per-granule color variation: warm burnt sienna, brick red, and occasional darker vulcanized crumbs.
	crumbTone := (idA - 0.5) * 0.14
	fineTone := (idB - 0.5) * 0.08
	warmShift := (macroNoise - 0.5) * 0.07
	rubber := ttrkrRGB{
		r: ttrkrClamp01(base.r + crumbTone*1.05 + fineTone + warmShift),
		g: ttrkrClamp01(base.g + crumbTone*0.55 + fineTone*0.65 + warmShift*0.5),
		b: ttrkrClamp01(base.b + crumbTone*0.40 + fineTone*0.50 + warmShift*0.35),
	}
	// Occasional darker recycled EPDM binder crumbs for authentic tartan look.
	if idA < 0.14 {
		rubber = ttrkrLerpRGB(rubber, ttrkrRGB{base.r * 0.56, base.g * 0.52, base.b * 0.50}, 0.55)
	}
	// Darken recessed pores between rubber granules.
	poreCol := ttrkrRGB{base.r * 0.34, base.g * 0.30, base.b * 0.28}
	col = ttrkrLerpRGB(rubber, poreCol, poreMask*0.65)

	// Running lane layout (strictly periodic across u with `repeat` lanes).
	lanePhase := u * repF
	laneF := lanePhase - math.Floor(lanePhase)
	distFromLine := math.Min(laneF, 1.0-laneF)

	// Crisp white lane divider stripe with slight granule-edge feathering.
	lineHalfW := 0.032
	edgeJitter := (microNoise - 0.5) * 0.004
	lineMask := 1.0 - ttrkrSmoothstep(lineHalfW-0.004+edgeJitter, lineHalfW+0.004+edgeJitter, distFromLine)

	// Directional spike-wear streaks along the vertical running direction, strongest in lane centers.
	laneCenter := math.Exp(-math.Pow((laneF-0.5)/0.26, 2.0))
	scuffStreak := ttrkrTileFBM(u, v, max(8, int(repF)*6), 3, 4, seedBase^0xA33)
	scuffAmt := ttrkrSmoothstep(0.46-0.24*wear, 0.86-0.14*wear, scuffStreak*0.72+detailNoise*0.28) * wear * (0.28 + 0.72*laneCenter)
	scuffAmt = ttrkrClamp(scuffAmt, 0, 0.85)

	// Subtle dark rubber shoe/spike scuffing and light dust in traffic track.
	scuffCol := ttrkrRGB{base.r * 0.48, base.g * 0.44, base.b * 0.42}
	col = ttrkrLerpRGB(col, scuffCol, scuffAmt*0.52)

	// Painted white lane lines sit over the rubber pebbles, partially chipped/faded by wear.
	paintChip := ttrkrSmoothstep(0.62-0.30*wear, 0.88-0.16*wear, detailNoise*0.65+poreMask*0.45) * wear * 0.55
	paintCov := ttrkrClamp01(lineMask * (1.0 - paintChip) * (0.94 - 0.14*poreMask))
	lineCol := ttrkrLerpRGB(ttrkrRGB{0.93, 0.93, 0.91}, ttrkrRGB{0.82, 0.81, 0.78}, wear*0.35+scuffAmt*0.25)
	col = ttrkrLerpRGB(col, lineCol, paintCov)

	// Heightfield: pebbled EPDM relief, dark interstitial pores, slight paint thickness, and spike micro-scuffs.
	height = 0.40 + 0.36*granuleBump - 0.24*poreMask + 0.04*(microNoise-0.5) + 0.025*paintCov - 0.045*scuffAmt*detailNoise

	// Matte, grippy vulcanized rubber roughness (high matte ~0.80..0.94; slightly smoother on painted stripes & worn center).
	rough = 0.81 + 0.11*poreMask - 0.06*granuleBump - 0.11*paintCov - 0.07*scuffAmt + 0.05*(microNoise-0.5)
	rough = ttrkrClamp(rough, 0.58, 0.97)

	aoBias = poreMask*0.55 + scuffAmt*0.10
	return col, height, rough, aoBias
}

// ttrkrEvalBlue synthesizes a championship cobalt-blue Mondo honeycomb-embossed synthetic track
// with crisp white lane lines and subtle directional spike scuff wear.
func ttrkrEvalBlue(
	u, v, repF, wear float64,
	hasTint bool, tintCol ttrkrRGB,
	hexCols, hexRows, grainFreq int,
	macroNoise, detailNoise, microNoise float64,
	seedBase uint64,
) (col ttrkrRGB, height, rough, aoBias float64) {
	// Strictly periodic hexagonal honeycomb embossing (Mondo Super X surface pattern).
	hexEdge, hexCenter, hexID := ttrkrTileHexGrid(u, v, hexCols, hexRows, seedBase^0xB11)

	// Raised honeycomb rib network surrounding recessed dimpled cells.
	hexRim := 1.0 - ttrkrSmoothstep(0.06, 0.22, hexEdge)
	hexCup := ttrkrSmoothstep(0.10, 0.42, hexEdge) * (0.65 + 0.35*(1.0-hexCenter))
	fineStipple := ttrkrTileFBM(u, v, grainFreq*2, grainFreq*2, 2, seedBase^0xB22)

	// Base championship cobalt-blue Mondo palette (or custom tint override).
	base := ttrkrRGB{0.11, 0.35, 0.72}
	if hasTint {
		base = tintCol
	}

	// Subtle tone shift between embossed rims (brighter cerulean) and honeycomb recesses (deeper cobalt).
	rimCol := ttrkrRGB{
		r: ttrkrClamp01(base.r*1.12 + 0.03),
		g: ttrkrClamp01(base.g*1.10 + 0.03),
		b: ttrkrClamp01(base.b*1.08 + 0.03),
	}
	cupCol := ttrkrRGB{
		r: ttrkrClamp01(base.r * 0.78),
		g: ttrkrClamp01(base.g * 0.80),
		b: ttrkrClamp01(base.b * 0.85),
	}

	cellJitter := (hexID-0.5)*0.045 + (macroNoise-0.5)*0.05
	col = ttrkrLerpRGB(cupCol, rimCol, hexRim)
	col = ttrkrRGB{
		r: ttrkrClamp01(col.r + cellJitter*0.85 + (microNoise-0.5)*0.025),
		g: ttrkrClamp01(col.g + cellJitter*0.95 + (microNoise-0.5)*0.025),
		b: ttrkrClamp01(col.b + cellJitter*1.05 + (microNoise-0.5)*0.025),
	}

	// Running lane layout (strictly periodic across u).
	lanePhase := u * repF
	laneF := lanePhase - math.Floor(lanePhase)
	distFromLine := math.Min(laneF, 1.0-laneF)

	lineHalfW := 0.030
	lineMask := 1.0 - ttrkrSmoothstep(lineHalfW-0.003, lineHalfW+0.003, distFromLine)

	// Directional spike scuffs running vertically along v, concentrated in lane running corridor.
	laneCenter := math.Exp(-math.Pow((laneF-0.5)/0.25, 2.0))
	spikeField := ttrkrTileFBM(u, v, max(12, int(repF)*10), 4, 4, seedBase^0xB33)
	spikeScratch := ttrkrSmoothstep(0.56-0.26*wear, 0.84-0.14*wear, spikeField) * wear * (0.25 + 0.75*laneCenter)
	chalkDust := ttrkrSmoothstep(0.50-0.22*wear, 0.88-0.12*wear, detailNoise*0.6+macroNoise*0.4) * wear * 0.45

	// Subtle chalky scuff marks and dark rubber abrasion streaks.
	chalkCol := ttrkrRGB{0.72, 0.78, 0.86}
	darkScuffCol := ttrkrRGB{base.r * 0.52, base.g * 0.55, base.b * 0.62}
	col = ttrkrLerpRGB(col, darkScuffCol, spikeScratch*0.45)
	col = ttrkrLerpRGB(col, chalkCol, chalkDust*0.30+spikeScratch*0.18)

	// Crisp athletic white lane lines with subtle wear chipping.
	paintFade := ttrkrSmoothstep(0.65-0.28*wear, 0.90-0.14*wear, detailNoise*0.7+spikeScratch*0.5) * wear * 0.45
	paintCov := ttrkrClamp01(lineMask * (1.0 - paintFade))
	lineCol := ttrkrLerpRGB(ttrkrRGB{0.95, 0.96, 0.97}, ttrkrRGB{0.84, 0.86, 0.89}, wear*0.28)
	col = ttrkrLerpRGB(col, lineCol, paintCov)

	// Height: embossed Mondo honeycomb ribs, micro rubber stipple, paint lift, and shallow spike scratches.
	height = 0.36 + 0.34*hexRim - 0.14*hexCup + 0.08*(fineStipple-0.5) + 0.02*paintCov - 0.06*spikeScratch

	// Grippy synthetic Mondo roughness: matte-satin on crests (~0.64..0.72), slightly rougher in dimples (~0.80).
	rough = 0.70 + 0.12*hexCup - 0.06*hexRim - 0.08*paintCov + 0.10*chalkDust - 0.05*spikeScratch + 0.04*(microNoise-0.5)
	rough = ttrkrClamp(rough, 0.50, 0.94)

	aoBias = hexCup*0.36 + spikeScratch*0.12
	return col, height, rough, aoBias
}

// ttrkrEvalGym synthesizes heavy-duty interlocking charcoal-black weight-room rubber floor tiles
// flecked with scattered colored EPDM speckles (white/blue/red), crisp bevel tile joints, and satin rubber sheen.
func ttrkrEvalGym(
	u, v float64, repeat int, wear float64,
	hasTint bool, tintCol ttrkrRGB,
	speckleFreq1, speckleFreq2 int,
	macroNoise, detailNoise, microNoise float64,
	seedBase uint64,
) (col ttrkrRGB, height, rough, aoBias float64) {
	repF := float64(repeat)
	gx := u*repF + 0.5
	gy := v*repF + 0.5
	tx := ((int(math.Floor(gx)) % repeat) + repeat) % repeat
	ty := ((int(math.Floor(gy)) % repeat) + repeat) % repeat
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	// Interlocking puzzle-tab displacement along tile edges, smoothly damped to 0 at tile corners
	// so 4-way corner joints remain crisp and strictly periodic across [0, 1).
	dampY := math.Sin(math.Pi * fy)
	dampY *= dampY
	dampX := math.Sin(math.Pi * fx)
	dampX *= dampX
	tabOffsetX := 0.038 * dampY * math.Sin(4.0*math.Pi*fy)
	tabOffsetY := 0.038 * dampX * math.Sin(4.0*math.Pi*fx)

	// Signed wrapped distance to the nearest vertical and horizontal interlocking joint.
	dxEdge := math.Abs(fx - tabOffsetX)
	if d2 := math.Abs((fx - 1.0) - tabOffsetX); d2 < dxEdge {
		dxEdge = d2
	}
	dyEdge := math.Abs(fy - tabOffsetY)
	if d2 := math.Abs((fy - 1.0) - tabOffsetY); d2 < dyEdge {
		dyEdge = d2
	}
	edgeDist := math.Min(dxEdge, dyEdge)

	// Crisp narrow joint groove + chamfered bevel slope.
	jointMask := 1.0 - ttrkrSmoothstep(0.008, 0.017, edgeDist)
	bevelSlope := ttrkrSmoothstep(0.012, 0.052, edgeDist) // 0 in joint, 1 on flat tile top

	// Base charcoal-black vulcanized rubber (or custom tint override).
	base := ttrkrRGB{0.125, 0.130, 0.140}
	if hasTint {
		base = tintCol
	}

	// Subtle per-tile tonal variation so adjacent interlocking mats read distinctly.
	tileHash := ttrkrHash2(uint64(tx), uint64(ty), seedBase^0xC01)
	tileTone := (tileHash - 0.5) * 0.028

	// Fine vulcanized rubber crumb grain + scattered colored EPDM speckles (white, blue, red).
	f1a, edgeA, idA := ttrkrTileVoronoi(u, v, speckleFreq1, speckleFreq1, seedBase^0xC11)
	f1b, _, idB := ttrkrTileVoronoi(u, v, speckleFreq2, speckleFreq2, seedBase^0xC22)

	grainBump := 0.55*(1.0-ttrkrClamp01(f1a*1.4)) + 0.45*(1.0-ttrkrClamp01(f1b*1.5))

	// Base dark vulcanized crumb tone.
	crumbTone := (idA-0.5)*0.035 + (microNoise-0.5)*0.025 + tileTone
	col = ttrkrRGB{
		r: ttrkrClamp01(base.r + crumbTone),
		g: ttrkrClamp01(base.g + crumbTone),
		b: ttrkrClamp01(base.b + crumbTone*1.05),
	}

	// Determine EPDM speckle color from fine Voronoi cell ID (only on solid crumb interior, not in deep joint).
	speckleMask := 0.0
	var speckleCol ttrkrRGB
	speckleSeed := ttrkrHash1(uint64(math.Floor(idB*100000.0)), seedBase^0xC33)
	speckleCore := 1.0 - ttrkrSmoothstep(0.24, 0.42, f1b)
	switch {
	case speckleSeed < 0.095:
		// Crisp white / light-gray EPDM fleck.
		speckleCol = ttrkrRGB{0.87, 0.88, 0.89}
		speckleMask = speckleCore * 0.92
	case speckleSeed < 0.165:
		// Athletic cobalt-blue EPDM fleck.
		speckleCol = ttrkrRGB{0.15, 0.44, 0.86}
		speckleMask = speckleCore * 0.88
	case speckleSeed < 0.215:
		// Vibrant gym-red EPDM fleck.
		speckleCol = ttrkrRGB{0.82, 0.18, 0.17}
		speckleMask = speckleCore * 0.88
	}
	// Secondary slightly larger scattered white/gray flecks for depth.
	if speckleMask < 0.05 && idA > 0.93 {
		speckleCol = ttrkrRGB{0.76, 0.78, 0.80}
		speckleMask = (1.0 - ttrkrSmoothstep(0.20, 0.38, f1a)) * 0.78
	}
	col = ttrkrLerpRGB(col, speckleCol, speckleMask*(1.0-jointMask*0.9))

	// Gym wear: chalk dust (magnesium carbonate) and matte dumbbell scuffing in tile centers.
	chalkNoise := ttrkrTileFBM(u, v, max(6, repeat*3), max(6, repeat*3), 4, seedBase^0xC44)
	chalkAmt := ttrkrSmoothstep(0.52-0.28*wear, 0.86-0.14*wear, chalkNoise*0.65+detailNoise*0.35) * wear * bevelSlope
	chalkAmt = ttrkrClamp(chalkAmt, 0, 0.65)
	col = ttrkrLerpRGB(col, ttrkrRGB{0.68, 0.69, 0.70}, chalkAmt*0.32)

	// Darken recessed interlocking joints.
	jointDark := 1.0 - jointMask*0.68 - (1.0-bevelSlope)*0.18
	col = ttrkrRGB{
		r: ttrkrClamp01(col.r * jointDark),
		g: ttrkrClamp01(col.g * jointDark),
		b: ttrkrClamp01(col.b * jointDark),
	}

	// Heightfield: flat tile plateau with crisp chamfered bevel into interlocking joint groove + fine rubber grain.
	height = 0.12 + 0.62*bevelSlope + 0.07*(grainBump-0.5)*bevelSlope + 0.025*(microNoise-0.5) - 0.04*jointMask

	// Slightly satin vulcanized rubber sheen (~0.46..0.56), rougher in joints (~0.84) and chalky scuffs.
	rough = 0.48 + 0.07*(1.0-grainBump) + 0.04*edgeA + 0.34*jointMask + 0.24*chalkAmt + 0.04*(microNoise-0.5)
	rough = ttrkrClamp(rough, 0.34, 0.92)

	aoBias = jointMask*0.78 + (1.0-bevelSlope)*0.28 + edgeA*0.08
	return col, height, rough, aoBias
}

// ttrkrTileHexGrid computes a strictly periodic hexagonal honeycomb grid on [0, 1) x [0, 1).
// cols and rows must be positive; rows must be even for exact vertical wrap continuity.
func ttrkrTileHexGrid(u, v float64, cols, rows int, seed uint64) (edgeDist, centerDist, cellID float64) {
	if cols < 2 {
		cols = 2
	}
	if rows < 2 {
		rows = 2
	}
	if rows%2 != 0 {
		rows++
	}
	cf := float64(cols)
	rf := float64(rows)
	px := u * cf
	py := v*rf + 0.5

	cx0 := int(math.Floor(px))
	cy0 := int(math.Floor(py))

	bestD1 := 1e9
	bestD2 := 1e9
	var bestID float64

	// Aspect factor approximates regular hexagons while keeping integer periodic wrap.
	const aspectY = 0.8660254037844386

	for dy := -2; dy <= 2; dy++ {
		ry := cy0 + dy
		wy := ((ry % rows) + rows) % rows
		rowShift := 0.0
		if wy%2 == 1 {
			rowShift = 0.5
		}
		for dx := -2; dx <= 2; dx++ {
			rx := cx0 + dx
			wx := ((rx % cols) + cols) % cols

			// Staggered hex center in unwrapped local coordinates.
			hx := float64(rx) + 0.5 + rowShift
			hy := float64(ry) + 0.5

			ddx := px - hx
			ddy := (py - hy) * aspectY
			d := math.Hypot(ddx, ddy)

			if d < bestD1 {
				bestD2 = bestD1
				bestD1 = d
				bestID = ttrkrHash2(uint64(wx), uint64(wy), seed)
			} else if d < bestD2 {
				bestD2 = d
			}
		}
	}

	edgeDist = ttrkrClamp01(bestD2 - bestD1)
	centerDist = ttrkrClamp01(bestD1 * 1.8)
	return edgeDist, centerDist, bestID
}

// ttrkrTileVoronoi computes a strictly periodic 2D Voronoi cellular pattern on [0, 1) x [0, 1).
func ttrkrTileVoronoi(u, v float64, cellsX, cellsY int, seed uint64) (f1, edge, cellID float64) {
	if cellsX < 1 {
		cellsX = 1
	}
	if cellsY < 1 {
		cellsY = 1
	}
	px := u * float64(cellsX)
	py := v * float64(cellsY)
	cx0 := int(math.Floor(px))
	cy0 := int(math.Floor(py))

	best1 := 1e9
	best2 := 1e9
	var bestID float64

	for dy := -1; dy <= 1; dy++ {
		ny := cy0 + dy
		wy := ((ny % cellsY) + cellsY) % cellsY
		for dx := -1; dx <= 1; dx++ {
			nx := cx0 + dx
			wx := ((nx % cellsX) + cellsX) % cellsX

			jx := 0.14 + 0.72*ttrkrHash2(uint64(wx), uint64(wy), seed^0x1111)
			jy := 0.14 + 0.72*ttrkrHash2(uint64(wx), uint64(wy), seed^0x2222)
			ddx := (float64(nx) + jx) - px
			ddy := (float64(ny) + jy) - py
			d := math.Hypot(ddx, ddy)

			if d < best1 {
				best2 = best1
				best1 = d
				bestID = ttrkrHash2(uint64(wx), uint64(wy), seed^0x3333)
			} else if d < best2 {
				best2 = d
			}
		}
	}

	edge = 1.0 - ttrkrSmoothstep(0.0, 0.22, best2-best1)
	return best1, edge, bestID
}

// ttrkrTileFBM evaluates strictly periodic multi-octave value noise on [0, 1) x [0, 1).
func ttrkrTileFBM(u, v float64, baseX, baseY, octaves int, seed uint64) float64 {
	if baseX < 1 {
		baseX = 1
	}
	if baseY < 1 {
		baseY = 1
	}
	if octaves < 1 {
		octaves = 1
	}
	sum := 0.0
	amp := 0.5
	norm := 0.0
	px := baseX
	py := baseY
	for i := 0; i < octaves; i++ {
		sum += amp * ttrkrPeriodicNoise(u, v, px, py, seed+uint64(i)*0x9E3779B9)
		norm += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func ttrkrPeriodicNoise(u, v float64, periodX, periodY int, seed uint64) float64 {
	x := u * float64(periodX)
	y := v * float64(periodY)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	x0 := ((ix % periodX) + periodX) % periodX
	y0 := ((iy % periodY) + periodY) % periodY
	x1 := (x0 + 1) % periodX
	y1 := (y0 + 1) % periodY

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	n00 := ttrkrHash2(uint64(x0), uint64(y0), seed)
	n10 := ttrkrHash2(uint64(x1), uint64(y0), seed)
	n01 := ttrkrHash2(uint64(x0), uint64(y1), seed)
	n11 := ttrkrHash2(uint64(x1), uint64(y1), seed)

	nx0 := ttrkrLerp(n00, n10, sx)
	nx1 := ttrkrLerp(n01, n11, sx)
	return ttrkrLerp(nx0, nx1, sy)
}

func ttrkrHash1(x, seed uint64) float64 {
	h := x*0x9E3779B97F4A7C15 ^ seed*0xBF58476D1CE4E5B9
	h = (h ^ (h >> 30)) * 0xBF58476D1CE4E5B9
	h = (h ^ (h >> 27)) * 0x94D049BB133111EB
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(uint64(1)<<53)
}

func ttrkrHash2(x, y, seed uint64) float64 {
	return ttrkrHash1(x*0x9E3779B97F4A7C15^y*0x517CC1B727220A95, seed)
}

func ttrkrSeamlessEdgeDiff(img *image.NRGBA) float64 {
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
		sum += ttrkrRGBDiff(cL, cR)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += ttrkrRGBDiff(cT, cB)
		count++
	}
	return sum / float64(count)
}

func ttrkrRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func ttrkrSetGray(img *image.NRGBA, x, y int, v float64) {
	b := ttrkrToByte(v)
	off := img.PixOffset(x, y)
	img.Pix[off] = b
	img.Pix[off+1] = b
	img.Pix[off+2] = b
	img.Pix[off+3] = 255
}

func ttrkrLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func ttrkrLerpRGB(a, b ttrkrRGB, t float64) ttrkrRGB {
	return ttrkrRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func ttrkrSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := ttrkrClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func ttrkrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func ttrkrClamp01(v float64) float64 {
	return ttrkrClamp(v, 0.0, 1.0)
}

func ttrkrToByte(v float64) uint8 {
	v = ttrkrClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func ttrkrRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
