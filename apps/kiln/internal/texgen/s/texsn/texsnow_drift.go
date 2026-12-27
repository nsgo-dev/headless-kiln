package texsn

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/png"
	"math"
	"os"
	"strconv"
	"strings"
)

const (
	tsndfDefaultStyle  = "windblown"
	tsndfDefaultSize   = 512
	tsndfMinSize       = 16
	tsndfMaxSize       = 4096
	tsndfDefaultRepeat = 3
	tsndfMinRepeat     = 1
	tsndfMaxRepeat     = 32
	tsndfDefaultWear   = 0.35
	tsndfMinWear       = 0.0
	tsndfMaxWear       = 1.0
	tsndfDefaultSeed   = int64(42)
)

var tsndfStyles = []string{"windblown", "crust", "trodden-slush"}

// tsndfVariant is the generator kiln gen tex snowdrift ran before it was merged into snow: these values draw what it drew, with the defaults and ranges it had.
var tsndfVariant = clikit.Variant{Command: &clikit.Command{Define: tsndfDefine, Out: clikit.OutMaps}, Values: tsndfStyles}

type tsndfOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tsndfReport struct {
	OutDir           string  `json:"outDir"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"mode"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanHeight       float64 `json:"meanHeight"`
	MeanAO           float64 `json:"meanAO"`
	GlazeFraction    float64 `json:"glazeFraction"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tsndfResult struct {
	clikit.Result
	tsndfReport
}

type tsndfRGB struct {
	r, g, b float64
}

type tsndfMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.NRGBA
	ao               *image.NRGBA
	height           *image.NRGBA
	meanLuminance    float64
	meanRoughness    float64
	meanHeight       float64
	meanAO           float64
	glazeFraction    float64
	seamlessEdgeDiff float64
}

func tsndfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&styleStr, "mode", tsndfDefaultStyle, "snowdrift surface `style` ("+strings.Join(tsndfStyles, ", ")+")")
	size := clikit.SizeVar(fs, tsndfDefaultSize, tsndfMinSize, tsndfMaxSize)
	fs.IntVar(&repeat, "repeat", tsndfDefaultRepeat, fmt.Sprintf("wind drift pattern `repeats` across tile (%d..%d)", tsndfMinRepeat, tsndfMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional snow albedo #RRGGBB hex `color` override")
	fs.Float64Var(&wear, "wear", tsndfDefaultWear, fmt.Sprintf("wind scour, refreeze glaze, or slush rut `wear` (%g..%g)", tsndfMinWear, tsndfMaxWear))
	fs.Int64Var(&seed, "seed", tsndfDefaultSeed, "deterministic integer `seed` for snowdrift variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex snow takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex snow requires -o <folder or albedo.png>")
		}

		style, err := tsndfParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tsndfMinRepeat || repeat > tsndfMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tsndfMinRepeat, tsndfMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tsndfMinWear || wear > tsndfMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tsndfMinWear, tsndfMaxWear, wear)
		}

		tintHex = strings.TrimSpace(tintHex)
		normalizedTint := ""
		if tintHex != "" {
			rgb, err := tsndfParseHexColor(tintHex)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			normalizedTint = tsndfFormatHexColor(rgb)
		}

		opts := tsndfOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   normalizedTint,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tsndfGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := tsndfResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texsnow"},
			tsndfReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tsndfParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	for _, valid := range tsndfStyles {
		if v == valid {
			return v, nil
		}
	}
	return "", fmt.Errorf("expected one of %s, got %q", strings.Join(tsndfStyles, ", "), s)
}

func tsndfParseHexColor(s string) (tsndfRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return tsndfRGB{}, fmt.Errorf("expected #RRGGBB or #RGB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tsndfRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tsndfRGB{
		r: float64((v>>16)&0xff) / 255.0,
		g: float64((v>>8)&0xff) / 255.0,
		b: float64(v&0xff) / 255.0,
	}, nil
}

func tsndfFormatHexColor(c tsndfRGB) string {
	return fmt.Sprintf("#%02X%02X%02X", tsndfToByte(c.r), tsndfToByte(c.g), tsndfToByte(c.b))
}

func tsndfGenerateFiles(opts tsndfOptions) (tsndfReport, error) {
	maps, err := tsndfSynthesize(opts)
	if err != nil {
		return tsndfReport{}, err
	}

	if err := os.MkdirAll(clikit.MapDir(opts.OutDir), 0o755); err != nil {
		return tsndfReport{}, fmt.Errorf("create output directory %s: %w", clikit.MapDir(opts.OutDir), err)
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
	for _, f := range files {
		if err := tsndfWritePNG(f.path, f.img); err != nil {
			return tsndfReport{}, err
		}
	}

	report := tsndfReport{
		OutDir:           clikit.MapDir(opts.OutDir),
		Albedo:           albedoPath,
		Normal:           normalPath,
		Roughness:        roughnessPath,
		AO:               aoPath,
		Height:           heightPath,
		Style:            opts.Style,
		Resolution:       [2]int{opts.Width, opts.Height},
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    maps.meanLuminance,
		MeanRoughness:    maps.meanRoughness,
		MeanHeight:       maps.meanHeight,
		MeanAO:           maps.meanAO,
		GlazeFraction:    maps.glazeFraction,
		SeamlessEdgeDiff: maps.seamlessEdgeDiff,
	}
	if opts.Width == opts.Height {
		report.Size = opts.Width
	}
	return report, nil
}

func tsndfWritePNG(path string, img *image.NRGBA) error {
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

func tsndfSynthesize(opts tsndfOptions) (*tsndfMaps, error) {
	if _, err := tsndfParseStyle(opts.Style); err != nil {
		return nil, err
	}
	if opts.Width < tsndfMinSize || opts.Width > tsndfMaxSize || opts.Height < tsndfMinSize || opts.Height > tsndfMaxSize {
		return nil, fmt.Errorf("size %dx%d out of range [%d..%d]", opts.Width, opts.Height, tsndfMinSize, tsndfMaxSize)
	}
	if opts.Repeat < tsndfMinRepeat || opts.Repeat > tsndfMaxRepeat {
		return nil, fmt.Errorf("repeat %d out of range [%d..%d]", opts.Repeat, tsndfMinRepeat, tsndfMaxRepeat)
	}

	var hasTint bool
	var tintColor tsndfRGB
	if opts.Tint != "" {
		var err error
		tintColor, err = tsndfParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		hasTint = true
	}

	width, height := opts.Width, opts.Height
	total := width * height
	heightField := make([]float64, total)
	roughField := make([]float64, total)
	albedoField := make([]tsndfRGB, total)

	seedBase := tsndfMixSeed(uint64(opts.Seed), 0x51a7c3d9e1f2048b)
	// The glint cell count follows each axis's side, so glints keep their pixel size on both axes.
	sparkleFreqX := min(max(width/2, 16), 256)
	sparkleFreqY := min(max(height/2, 16), 256)

	var sumLuma, sumRough, sumHeight float64
	var glazeCount int

	for y := 0; y < height; y++ {
		v := float64(y) / float64(height)
		for x := 0; x < width; x++ {
			u := float64(x) / float64(width)
			idx := y*width + x

			var col tsndfRGB
			var h, r float64
			var isGlaze bool

			switch opts.Style {
			case "windblown":
				col, h, r, isGlaze = tsndfEvalPowder(u, v, opts.Repeat, opts.Wear, sparkleFreqX, sparkleFreqY, seedBase)
			case "crust":
				col, h, r, isGlaze = tsndfEvalCrust(u, v, opts.Repeat, opts.Wear, sparkleFreqX, sparkleFreqY, seedBase)
			case "trodden-slush":
				col, h, r, isGlaze = tsndfEvalSlush(u, v, opts.Repeat, opts.Wear, seedBase)
			}

			if hasTint {
				col = tsndfApplyTint(col, tintColor, opts.Style)
			}

			h = tsndfClamp01(h)
			r = tsndfClamp01(r)
			col = tsndfClampRGB(col)

			heightField[idx] = h
			roughField[idx] = r
			albedoField[idx] = col

			sumLuma += tsndfLuminance(col)
			sumRough += r
			sumHeight += h
			if isGlaze {
				glazeCount++
			}
		}
	}

	normalStrength := 3.2
	aoStrength := 0.55
	switch opts.Style {
	case "windblown":
		normalStrength = 2.6 + 0.8*opts.Wear
		aoStrength = 0.42 + 0.12*opts.Wear
	case "crust":
		normalStrength = 3.8 + 1.1*opts.Wear
		aoStrength = 0.58 + 0.14*opts.Wear
	case "trodden-slush":
		normalStrength = 4.5 + 1.2*opts.Wear
		aoStrength = 0.72 + 0.14*opts.Wear
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	normalImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	roughImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	aoImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	heightImg := image.NewNRGBA(image.Rect(0, 0, width, height))

	// Scale normal derivative relative to texture resolution so slope angles stay consistent across sizes.
	gradScaleX := max(normalStrength*(float64(width)/128.0), 0.8)
	gradScaleY := max(normalStrength*(float64(height)/128.0), 0.8)

	var sumAO float64
	for y := 0; y < height; y++ {
		ym1 := (y - 1 + height) % height
		yp1 := (y + 1) % height
		ym2 := (y - 2 + height) % height
		yp2 := (y + 2) % height
		ym4 := (y - 4 + height) % height
		yp4 := (y + 4) % height

		for x := 0; x < width; x++ {
			xm1 := (x - 1 + width) % width
			xp1 := (x + 1) % width
			xm2 := (x - 2 + width) % width
			xp2 := (x + 2) % width
			xm4 := (x - 4 + width) % width
			xp4 := (x + 4) % width

			idx := y*width + x
			off := idx * 4

			// Albedo
			c := albedoField[idx]
			albedoImg.Pix[off] = tsndfToByte(c.r)
			albedoImg.Pix[off+1] = tsndfToByte(c.g)
			albedoImg.Pix[off+2] = tsndfToByte(c.b)
			albedoImg.Pix[off+3] = 255

			// Height
			hb := tsndfToByte(heightField[idx])
			heightImg.Pix[off] = hb
			heightImg.Pix[off+1] = hb
			heightImg.Pix[off+2] = hb
			heightImg.Pix[off+3] = 255

			// Roughness
			rb := tsndfToByte(roughField[idx])
			roughImg.Pix[off] = rb
			roughImg.Pix[off+1] = rb
			roughImg.Pix[off+2] = rb
			roughImg.Pix[off+3] = 255

			// Tangent-space normal via Sobel kernel with toroidal wrap
			hTL := heightField[ym1*width+xm1]
			hT := heightField[ym1*width+x]
			hTR := heightField[ym1*width+xp1]
			hL := heightField[y*width+xm1]
			hR := heightField[y*width+xp1]
			hBL := heightField[yp1*width+xm1]
			hB := heightField[yp1*width+x]
			hBR := heightField[yp1*width+xp1]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.125 * gradScaleX
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.125 * gradScaleY

			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.Pix[off] = tsndfToByte(nx*0.5 + 0.5)
			normalImg.Pix[off+1] = tsndfToByte(ny*0.5 + 0.5)
			normalImg.Pix[off+2] = tsndfToByte(nz*0.5 + 0.5)
			normalImg.Pix[off+3] = 255

			// Multi-radius cavity ambient occlusion with toroidal wrap
			hc := heightField[idx]
			avgNear := (hL + hR + hT + hB) * 0.25
			avgMid := (heightField[y*width+xm2] + heightField[y*width+xp2] + heightField[ym2*width+x] + heightField[yp2*width+x]) * 0.25
			avgFar := (heightField[y*width+xm4] + heightField[y*width+xp4] + heightField[ym4*width+x] + heightField[yp4*width+x]) * 0.25

			cavity := math.Max(0, avgNear-hc)*1.4 + math.Max(0, avgMid-hc)*1.1 + math.Max(0, avgFar-hc)*0.9
			aoVal := tsndfClamp01(1.0 - cavity*aoStrength*2.2 - (1.0-hc)*aoStrength*0.28)
			sumAO += aoVal

			aob := tsndfToByte(aoVal)
			aoImg.Pix[off] = aob
			aoImg.Pix[off+1] = aob
			aoImg.Pix[off+2] = aob
			aoImg.Pix[off+3] = 255
		}
	}

	invTotal := 1.0 / float64(total)
	return &tsndfMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		ao:               aoImg,
		height:           heightImg,
		meanLuminance:    tsndfRound4(sumLuma * invTotal),
		meanRoughness:    tsndfRound4(sumRough * invTotal),
		meanHeight:       tsndfRound4(sumHeight * invTotal),
		meanAO:           tsndfRound4(sumAO * invTotal),
		glazeFraction:    tsndfRound4(float64(glazeCount) * invTotal),
		seamlessEdgeDiff: tsndfRound4(tsndfSeamlessEdgeDiff(albedoImg)),
	}, nil
}

// tsndfEvalPowder synthesizes soft wind-carved sastrugi snowdrifts with cool-blue shadow troughs,
// bright sunlit crests, and crisp sparkling ice-crystal micro-roughness glints.
func tsndfEvalPowder(u, v float64, repeat int, wear float64, sparkleFreqX, sparkleFreqY int, seed uint64) (tsndfRGB, float64, float64, bool) {
	rep := repeat
	// Gentle wind-domain warp so sastrugi dunes curve organically while remaining strictly periodic.
	warpU := (tsndfFBM(u, v, rep, rep, 3, seed^0x1111) - 0.5) * (0.14 + 0.08*wear)
	warpV := (tsndfFBM(u+0.37, v+0.19, rep, rep, 3, seed^0x2222) - 0.5) * (0.10 + 0.06*wear)
	wu := tsndfWrap01(u + warpU)
	wv := tsndfWrap01(v + warpV)

	// Asymmetric sastrugi wave profile: gentle windward rise, steeper undercut leeward drop.
	// Use exact integer wave counts along both axes for strict toroidal periodicity.
	repV := rep / 2
	if repV < 1 {
		repV = 1
	}
	phase := 2.0 * math.Pi * (float64(rep)*wu + float64(repV)*wv)
	waveBase := 0.5 + 0.5*math.Sin(phase+0.42*math.Sin(phase))
	// Elongated directional drift modulation (stretched along wind axis).
	driftMacro := tsndfFBM(wu, wv, rep, rep*2, 4, seed^0x3333)
	// Fine wind-blown ripples perpendicular to wind direction.
	ripplePhase := 2.0 * math.Pi * (float64(rep*4)*wu + 0.25*tsndfFBM(wu, wv, rep*2, rep*2, 2, seed^0x4444))
	ripples := 0.5 + 0.5*math.Sin(ripplePhase)
	fineGrain := tsndfFBM(u, v, rep*8, rep*8, 3, seed^0x5555)

	height := 0.48*waveBase + 0.36*driftMacro + (0.08+0.07*wear)*ripples + 0.06*fineGrain
	height = tsndfClamp01(height)

	// Subsurface cool-blue shadow tint in troughs, crisp luminous white on sunlit crests.
	troughCol := tsndfRGB{0.71, 0.82, 0.93}
	midCol := tsndfRGB{0.89, 0.93, 0.97}
	crestCol := tsndfRGB{0.97, 0.99, 1.00}

	t := tsndfSmoothstep(0.18, 0.86, height)
	var col tsndfRGB
	if t < 0.5 {
		col = tsndfLerpRGB(troughCol, midCol, t*2.0)
	} else {
		col = tsndfLerpRGB(midCol, crestCol, (t-0.5)*2.0)
	}
	// Subtle blue-shift enhancement in wind-scoured troughs as wear increases.
	scour := tsndfSmoothstep(0.45, 0.15, height) * wear * 0.18
	col = tsndfLerpRGB(col, tsndfRGB{0.64, 0.77, 0.91}, scour)

	// Powdery matte snow base roughness with sparse pinpoint sparkling ice-crystal glints.
	roughness := 0.84 - 0.09*t - 0.06*wear + (fineGrain-0.5)*0.08
	glintVal := tsndfSparkleNoise(u, v, sparkleFreqX, sparkleFreqY, seed^0x6666)
	glintThresh := 0.965 - 0.015*t
	isGlaze := false
	if glintVal > glintThresh {
		gStrength := tsndfClamp01((glintVal - glintThresh) / (1.0 - glintThresh))
		roughness = tsndfLerp(roughness, 0.12, 0.85*gStrength)
		col = tsndfLerpRGB(col, tsndfRGB{1.0, 1.0, 1.0}, 0.45*gStrength)
		isGlaze = true
	}

	return col, height, tsndfClamp(roughness, 0.10, 0.94), isGlaze
}

// tsndfEvalCrust synthesizes hard wind-packed sun-glazed alpine snowpack with scalloped
// wind-eroded ridges, icy low-roughness refrozen glaze patches, and windswept dust streaks.
func tsndfEvalCrust(u, v float64, repeat int, wear float64, sparkleFreqX, sparkleFreqY int, seed uint64) (tsndfRGB, float64, float64, bool) {
	rep := repeat
	warpU := (tsndfFBM(u, v, rep, rep, 3, seed^0x7101) - 0.5) * 0.16
	warpV := (tsndfFBM(u+0.41, v+0.27, rep, rep, 3, seed^0x7202) - 0.5) * 0.12
	wu := tsndfWrap01(u + warpU)
	wv := tsndfWrap01(v + warpV)

	// Scalloped wind-cupped hollows using periodic Worley cellular distance.
	f1, f2, _ := tsndfWorley(wu, wv, rep*2, rep*2, seed^0x7303)
	scallopHollow := tsndfSmoothstep(0.05, 0.75, f1)
	ridgeEdge := 1.0 - tsndfSmoothstep(0.02, 0.22, f2-f1)

	// Hard wind-packed ridge fBm.
	ridgeNoise := tsndfRidgeFBM(wu, wv, rep, rep*2, 4, seed^0x7404)
	microCrust := tsndfFBM(u, v, rep*6, rep*6, 3, seed^0x7505)

	height := 0.42*ridgeNoise + 0.34*scallopHollow + 0.14*ridgeEdge + 0.10*microCrust
	height = tsndfClamp01(height)

	// Refrozen icy sun-glaze patches concentrated on wind-packed upper slabs and hollow floors.
	glazeField := tsndfFBM(wu, wv, rep*2, rep*2, 3, seed^0x7606)
	glazeMask := tsndfSmoothstep(0.56-0.24*wear, 0.74-0.18*wear, glazeField*0.7+ridgeNoise*0.3)

	// Windswept alpine mineral dust streaks aligned with wind axis.
	dustStreak := tsndfFBM(wu, wv, rep, rep*5, 4, seed^0x7707)
	dustMask := tsndfSmoothstep(0.62-0.20*wear, 0.85-0.12*wear, dustStreak) * (0.22 + 0.55*wear) * (1.0 - 0.45*glazeMask)

	// Palette: wind-packed pale snowpack, translucent glacial ice glaze, alpine dust streaks.
	shadowCol := tsndfRGB{0.68, 0.77, 0.87}
	packCol := tsndfRGB{0.87, 0.91, 0.95}
	crestCol := tsndfRGB{0.94, 0.96, 0.98}
	glazeCol := tsndfRGB{0.78, 0.88, 0.96}
	dustCol := tsndfRGB{0.62, 0.58, 0.52}

	col := tsndfLerpRGB(shadowCol, packCol, tsndfSmoothstep(0.15, 0.65, height))
	col = tsndfLerpRGB(col, crestCol, tsndfSmoothstep(0.62, 0.95, height))
	col = tsndfLerpRGB(col, glazeCol, glazeMask*0.55)
	col = tsndfLerpRGB(col, dustCol, tsndfClamp01(dustMask))

	// Roughness: crisp low-roughness refrozen glaze vs abraded granular wind-slab rims.
	baseRough := 0.64 - 0.12*ridgeEdge + (microCrust-0.5)*0.12
	roughness := tsndfLerp(baseRough, 0.18+0.08*microCrust, glazeMask)
	roughness = tsndfLerp(roughness, 0.78, tsndfClamp01(dustMask)*0.6)

	// Occasional crystal glint on sun-glazed crust.
	glintVal := tsndfSparkleNoise(u, v, sparkleFreqX, sparkleFreqY, seed^0x7808)
	if glintVal > 0.972 {
		roughness = math.Min(roughness, 0.14)
	}

	isGlaze := glazeMask > 0.45 || roughness < 0.28
	return col, height, tsndfClamp(roughness, 0.12, 0.88), isGlaze
}

// tsndfEvalSlush synthesizes trodden winter-road slushy snow with dark wet-ice ruts,
// compacted grey-brown meltwater slush pockets, and clumpy granular snow mounds.
func tsndfEvalSlush(u, v float64, repeat int, wear float64, seed uint64) (tsndfRGB, float64, float64, bool) {
	rep := repeat
	// Domain warp along travel axis so wheel/boot ruts meander naturally yet tile seamlessly.
	rutWarp := (tsndfFBM(u, v, rep, rep, 3, seed^0x9101) - 0.5) * 0.18
	wu := tsndfWrap01(u + rutWarp)
	wv := tsndfWrap01(v + (tsndfFBM(u+0.29, v+0.61, rep, rep, 2, seed^0x9202)-0.5)*0.08)

	// Parallel trodden ruts running along V with periodic frequency across U.
	rutWave := 0.5 + 0.5*math.Cos(2.0*math.Pi*float64(rep)*wu)
	rutDepth := tsndfSmoothstep(0.25, 0.85, 1.0-rutWave)

	// Footprints and compacted melt pockets via periodic Worley cells.
	f1, f2, cellHash := tsndfWorley(wu, wv, rep*3, rep*3, seed^0x9303)
	clumpHeight := tsndfSmoothstep(0.05, 0.65, f2-f1) * (0.65 + 0.35*cellHash)
	puddlePocket := 1.0 - tsndfSmoothstep(0.08, 0.45, f1)

	macroNoise := tsndfFBM(wu, wv, rep*2, rep*2, 4, seed^0x9404)
	granular := tsndfFBM(u, v, rep*10, rep*10, 3, seed^0x9505)

	// Combine mounds and recessed wet ruts/pockets.
	moundField := 0.48*rutWave + 0.28*clumpHeight + 0.16*macroNoise + 0.08*granular
	depress := rutDepth*(0.42+0.26*wear) + puddlePocket*(0.18+0.18*wear)*(1.0-0.5*rutWave)
	height := tsndfClamp01(moundField - depress*0.72 + 0.18)

	// Slush/meltwater level rises with wear.
	waterLine := 0.36 + 0.22*wear
	wetMask := tsndfSmoothstep(waterLine+0.12, waterLine-0.10, height)
	slushRim := tsndfSmoothstep(waterLine+0.24, waterLine-0.02, height) * (1.0 - wetMask)

	// Grime contamination stronger near ruts and at higher wear.
	grimeNoise := tsndfFBM(wu, wv, rep*4, rep*4, 3, seed^0x9606)
	grime := tsndfClamp01((0.25 + 0.55*wear) * (0.55*grimeNoise + 0.45*rutDepth))

	// Palette: dark wet-ice meltwater, grey-brown compacted slush, dirty granular snow mounds.
	wetIceCol := tsndfRGB{0.20, 0.22, 0.25}
	slushCol := tsndfRGB{0.40, 0.39, 0.37}
	dirtySnowCol := tsndfRGB{0.68, 0.70, 0.72}
	moundSnowCol := tsndfRGB{0.84, 0.87, 0.90}

	snowCol := tsndfLerpRGB(dirtySnowCol, moundSnowCol, tsndfSmoothstep(waterLine+0.08, 0.90, height))
	snowCol = tsndfLerpRGB(snowCol, tsndfRGB{0.46, 0.43, 0.39}, grime*0.42)

	col := snowCol
	col = tsndfLerpRGB(col, slushCol, slushRim*0.78)
	col = tsndfLerpRGB(col, wetIceCol, wetMask*0.92)

	// Roughness: mirror-slick wet meltwater ruts (0.06..0.16) vs clumpy granular snow mounds (0.64..0.82).
	moundRough := 0.68 + 0.14*granular - 0.08*grime
	roughness := tsndfLerp(moundRough, 0.34+0.10*granular, slushRim)
	roughness = tsndfLerp(roughness, 0.08+0.07*granular, wetMask)

	// Flatten micro-height inside standing meltwater pockets.
	height = tsndfLerp(height, waterLine*0.55, wetMask*0.65)

	isGlaze := wetMask > 0.35 || roughness < 0.25
	return col, tsndfClamp01(height), tsndfClamp(roughness, 0.06, 0.88), isGlaze
}

func tsndfApplyTint(base, tint tsndfRGB, style string) tsndfRGB {
	luma := tsndfLuminance(base)
	strength := 0.55
	if style == "trodden-slush" {
		// Preserve dark wet-ice grime contrast while tinting the snow component.
		strength = 0.25 + 0.35*tsndfSmoothstep(0.25, 0.75, luma)
	}
	tinted := tsndfRGB{
		r: base.r * (0.4 + 0.6*tint.r),
		g: base.g * (0.4 + 0.6*tint.g),
		b: base.b * (0.4 + 0.6*tint.b),
	}
	// Blend toward tint-weighted luminance so bright snow takes on the requested hue cleanly.
	hueLift := tsndfRGB{
		r: luma * tint.r,
		g: luma * tint.g,
		b: luma * tint.b,
	}
	blended := tsndfLerpRGB(tinted, hueLift, 0.45)
	return tsndfLerpRGB(base, blended, strength)
}

// tsndfFBM computes periodic fractal Brownian motion over [0, 1)^2 with integer base periods px, py.
func tsndfFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	sum := 0.0
	amp := 0.5
	norm := 0.0
	curPX := px
	curPY := py
	for i := 0; i < octaves; i++ {
		sum += amp * tsndfPeriodicValueNoise(u, v, curPX, curPY, seed+uint64(i)*0x9e3779b97f4a7c15)
		norm += amp
		amp *= 0.5
		curPX *= 2
		curPY *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

// tsndfRidgeFBM computes periodic ridged multifractal noise for sharp wind-eroded snow ridges.
func tsndfRidgeFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	sum := 0.0
	amp := 0.5
	norm := 0.0
	curPX := px
	curPY := py
	for i := 0; i < octaves; i++ {
		n := tsndfPeriodicValueNoise(u, v, curPX, curPY, seed+uint64(i)*0xbf58476d1ce4e5b9)
		r := 1.0 - math.Abs(n*2.0-1.0)
		r = r * r
		sum += amp * r
		norm += amp
		amp *= 0.5
		curPX *= 2
		curPY *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

// tsndfPeriodicValueNoise evaluates C^2-smooth tileable value noise on [0, 1)^2 with integer period (px, py).
func tsndfPeriodicValueNoise(u, v float64, px, py int, seed uint64) float64 {
	x := tsndfWrap01(u) * float64(px)
	y := tsndfWrap01(v) * float64(py)

	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)

	sx := tsndfQuintic(fx)
	sy := tsndfQuintic(fy)

	ix0 := tsndfMod(x0, px)
	iy0 := tsndfMod(y0, py)
	ix1 := (ix0 + 1) % px
	iy1 := (iy0 + 1) % py

	n00 := tsndfHash01(ix0, iy0, seed)
	n10 := tsndfHash01(ix1, iy0, seed)
	n01 := tsndfHash01(ix0, iy1, seed)
	n11 := tsndfHash01(ix1, iy1, seed)

	nx0 := tsndfLerp(n00, n10, sx)
	nx1 := tsndfLerp(n01, n11, sx)
	return tsndfLerp(nx0, nx1, sy)
}

// tsndfWorley computes periodic cellular (Worley) F1, F2 distances and closest cell hash on [0, 1)^2.
func tsndfWorley(u, v float64, px, py int, seed uint64) (float64, float64, float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := tsndfWrap01(u) * float64(px)
	y := tsndfWrap01(v) * float64(py)

	cx := int(math.Floor(x))
	cy := int(math.Floor(y))

	f1 := 1e9
	f2 := 1e9
	bestHash := 0.5

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx := cx + dx
			ny := cy + dy
			wx := tsndfMod(nx, px)
			wy := tsndfMod(ny, py)

			jx := tsndfHash01(wx, wy, seed^0x243f6a8885a308d3)
			jy := tsndfHash01(wx, wy, seed^0x13198a2e03707344)

			pxPos := float64(nx) + jx
			pyPos := float64(ny) + jy
			ddx := x - pxPos
			ddy := y - pyPos
			dist := math.Sqrt(ddx*ddx + ddy*ddy)

			if dist < f1 {
				f2 = f1
				f1 = dist
				bestHash = tsndfHash01(wx, wy, seed^0xa4093822299f31d0)
			} else if dist < f2 {
				f2 = dist
			}
		}
	}
	return f1, f2, bestHash
}

// tsndfSparkleNoise returns periodic pinpoint crystal glint intensity in [0, 1].
func tsndfSparkleNoise(u, v float64, freqX, freqY int, seed uint64) float64 {
	x := tsndfMod(int(math.Floor(tsndfWrap01(u)*float64(freqX))), freqX)
	y := tsndfMod(int(math.Floor(tsndfWrap01(v)*float64(freqY))), freqY)
	return tsndfHash01(x, y, seed)
}

func tsndfMixSeed(a, b uint64) uint64 {
	z := a ^ b
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func tsndfHash01(x, y int, seed uint64) float64 {
	h := seed ^ (uint64(uint32(x)) * 0x9e3779b185ebca87) ^ (uint64(uint32(y)) * 0xc2b2ae3d27d4eb4f)
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) / float64(1<<53)
}

func tsndfSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w := b.Dx()
	h := b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		offL := y * img.Stride
		offR := y*img.Stride + (w-1)*4
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[offL+c])-float64(img.Pix[offR+c])) / 255.0
			count++
		}
	}
	for x := 0; x < w; x++ {
		offT := x * 4
		offB := (h-1)*img.Stride + x*4
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[offT+c])-float64(img.Pix[offB+c])) / 255.0
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func tsndfQuintic(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tsndfSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tsndfClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tsndfLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tsndfLerpRGB(a, b tsndfRGB, t float64) tsndfRGB {
	return tsndfRGB{
		r: tsndfLerp(a.r, b.r, t),
		g: tsndfLerp(a.g, b.g, t),
		b: tsndfLerp(a.b, b.b, t),
	}
}

func tsndfClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tsndfClamp01(v float64) float64 {
	return tsndfClamp(v, 0.0, 1.0)
}

func tsndfClampRGB(c tsndfRGB) tsndfRGB {
	return tsndfRGB{
		r: tsndfClamp01(c.r),
		g: tsndfClamp01(c.g),
		b: tsndfClamp01(c.b),
	}
}

func tsndfWrap01(v float64) float64 {
	v = math.Mod(v, 1.0)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tsndfMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tsndfLuminance(c tsndfRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func tsndfToByte(v float64) uint8 {
	return uint8(math.Round(tsndfClamp01(v) * 255.0))
}

func tsndfRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
