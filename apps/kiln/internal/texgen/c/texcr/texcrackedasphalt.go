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

var TexcrackedasphaltCommand = &clikit.Command{
	Name:    "texcrackedasphalt",
	Summary: "Generate seamless procedural weathered highway asphalt with tar-sealed cracks, freshly patched urban street asphalt, and rain-dampened oil-sheen parking lot tarmac PBR textures",
	Define:  tcrkaDefine,
}

const (
	tcrkaMinSize       = 16
	tcrkaMaxSize       = 4096
	tcrkaDefaultSize   = 512
	tcrkaMinRepeat     = 1
	tcrkaMaxRepeat     = 64
	tcrkaDefaultRepeat = 4
	tcrkaMinWear       = 0.0
	tcrkaMaxWear       = 1.0
	tcrkaDefaultWear   = 0.35
	tcrkaDefaultSeed   = int64(42)
)

type tcrkaStyle string

const (
	tcrkaStyleTarSeal tcrkaStyle = "tarseal"
	tcrkaStylePatched tcrkaStyle = "patched"
	tcrkaStyleWet     tcrkaStyle = "wet"
)

type tcrkaRGB struct {
	r, g, b float64
}

type tcrkaOptions struct {
	Width      int
	Height     int
	Repeat     int
	Style      tcrkaStyle
	TintName   string
	TintRGB    tcrkaRGB
	TintActive bool
	Wear       float64
	Seed       int64
}

type tcrkaPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tcrkaReport struct {
	Output           string  `json:"output"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MeanHeight       float64 `json:"meanHeight"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tcrkaResult struct {
	clikit.Result
	tcrkaReport
}

type tcrkaMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.NRGBA
	ao               *image.NRGBA
	height           *image.NRGBA
	meanLuminance    float64
	meanRoughness    float64
	meanAO           float64
	meanHeight       float64
	seamlessEdgeDiff float64
}

type tcrkaSample struct {
	albedo    tcrkaRGB
	height    float64
	roughness float64
	ao        float64
	slopeX    float64
	slopeY    float64
}

type tcrkaWorleyRes struct {
	f1   float64
	f2   float64
	edge float64
	id   uint64
}

func tcrkaListStyles() []string {
	return []string{
		string(tcrkaStyleTarSeal),
		string(tcrkaStylePatched),
		string(tcrkaStyleWet),
	}
}

func tcrkaParseStyle(raw string) (tcrkaStyle, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(tcrkaStyleTarSeal):
		return tcrkaStyleTarSeal, nil
	case string(tcrkaStylePatched):
		return tcrkaStylePatched, nil
	case string(tcrkaStyleWet):
		return tcrkaStyleWet, nil
	default:
		return "", fmt.Errorf("unknown style %q (want one of: %s)", raw, strings.Join(tcrkaListStyles(), ", "))
	}
}

func tcrkaParseTint(raw string) (string, tcrkaRGB, bool, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "", "none":
		return "none", tcrkaRGB{}, false, nil
	case "charcoal":
		return "charcoal", tcrkaRGB{0.28, 0.30, 0.33}, true, nil
	case "slate":
		return "slate", tcrkaRGB{0.36, 0.42, 0.48}, true, nil
	case "warm", "dust":
		return s, tcrkaRGB{0.58, 0.50, 0.40}, true, nil
	case "cool":
		return "cool", tcrkaRGB{0.34, 0.40, 0.48}, true, nil
	case "ochre":
		return "ochre", tcrkaRGB{0.68, 0.54, 0.30}, true, nil
	case "rust":
		return "rust", tcrkaRGB{0.62, 0.34, 0.24}, true, nil
	}

	hex := strings.TrimPrefix(s, "#")
	if len(hex) == 6 {
		rv, errR := strconv.ParseUint(hex[0:2], 16, 8)
		gv, errG := strconv.ParseUint(hex[2:4], 16, 8)
		bv, errB := strconv.ParseUint(hex[4:6], 16, 8)
		if errR == nil && errG == nil && errB == nil {
			return "#" + hex, tcrkaRGB{
				r: float64(rv) / 255.0,
				g: float64(gv) / 255.0,
				b: float64(bv) / 255.0,
			}, true, nil
		}
	}

	return "", tcrkaRGB{}, false, fmt.Errorf("invalid tint %q (want none, charcoal, slate, warm, cool, ochre, rust, or #RRGGBB)", raw)
}

func tcrkaDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		styleStr string
		repeat   int
		tintStr  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output directory, file prefix, or albedo PNG `path` for the 5-map PBR set (required)")
	fs.StringVar(&styleStr, "style", string(tcrkaStyleTarSeal), "cracked asphalt surface `style` ("+strings.Join(tcrkaListStyles(), ", ")+")")
	size := clikit.SizeVar(fs, tcrkaDefaultSize, tcrkaMinSize, tcrkaMaxSize)
	fs.IntVar(&repeat, "repeat", tcrkaDefaultRepeat, fmt.Sprintf("crack network and patch `repeat` count per tile (%d..%d)", tcrkaMinRepeat, tcrkaMaxRepeat))
	fs.StringVar(&tintStr, "tint", "none", "optional mineral or dust `tint` (none, charcoal, slate, warm, cool, ochre, rust, or #RRGGBB)")
	fs.Float64Var(&wear, "wear", tcrkaDefaultWear, fmt.Sprintf("crack density, pothole spalling, and aggregate raveling `wear` (%g..%g)", tcrkaMinWear, tcrkaMaxWear))
	fs.Int64Var(&seed, "seed", tcrkaDefaultSeed, "deterministic integer `seed` for cracks, aggregate, patches, and puddles")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex crackedasphalt takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen tex crackedasphalt requires -o <path>")
		}

		style, err := tcrkaParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tcrkaCheckIntRange("repeat", repeat, tcrkaMinRepeat, tcrkaMaxRepeat); err != nil {
			return err
		}
		tintName, tintRGB, tintActive, err := tcrkaParseTint(tintStr)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}
		if err := tcrkaCheckFloatRange("wear", wear, tcrkaMinWear, tcrkaMaxWear); err != nil {
			return err
		}

		opts := tcrkaOptions{
			Width:      size.W,
			Height:     size.H,
			Repeat:     repeat,
			Style:      style,
			TintName:   tintName,
			TintRGB:    tintRGB,
			TintActive: tintActive,
			Wear:       wear,
			Seed:       seed,
		}

		maps := tcrkaSynthesize(opts)
		paths := tcrkaResolvePaths(outPath)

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
			if err := tcrkaWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		report := tcrkaReport{
			Output:           outPath,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Resolution:       [2]int{opts.Width, opts.Height},
			Style:            string(opts.Style),
			Repeat:           opts.Repeat,
			Tint:             opts.TintName,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    tcrkaRound4(maps.meanLuminance),
			MeanRoughness:    tcrkaRound4(maps.meanRoughness),
			MeanAO:           tcrkaRound4(maps.meanAO),
			MeanHeight:       tcrkaRound4(maps.meanHeight),
			SeamlessEdgeDiff: tcrkaRound4(maps.seamlessEdgeDiff),
		}
		if opts.Width == opts.Height {
			report.Size = opts.Width
		}

		doc := tcrkaResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texcrackedasphalt"},
			tcrkaReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.TintName, opts.Wear, opts.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrkaResolvePaths(outPath string) tcrkaPaths {
	isDir := strings.HasSuffix(outPath, string(os.PathSeparator)) || strings.HasSuffix(outPath, "/")
	if !isDir {
		if info, err := os.Stat(outPath); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tcrkaPaths{
			albedo:    filepath.Join(outPath, "albedo.png"),
			normal:    filepath.Join(outPath, "normal.png"),
			roughness: filepath.Join(outPath, "roughness.png"),
			ao:        filepath.Join(outPath, "ao.png"),
			height:    filepath.Join(outPath, "height.png"),
		}
	}
	stem := outPath
	if strings.EqualFold(filepath.Ext(stem), ".png") {
		stem = stem[:len(stem)-4]
	}
	return tcrkaPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tcrkaWritePNG(path string, img *image.NRGBA) error {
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

func tcrkaSynthesize(opts tcrkaOptions) tcrkaMaps {
	w, h := opts.Width, opts.Height
	rect := image.Rect(0, 0, w, h)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	heights := make([]float64, w*h)
	slopesX := make([]float64, w*h)
	slopesY := make([]float64, w*h)

	var sumLuma, sumRough, sumAO, sumHeight float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := tcrkaEvalPixel(u, v, opts)

			idx := y*w + x
			heights[idx] = s.height
			slopesX[idx] = s.slopeX
			slopesY[idx] = s.slopeY

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tcrkaToU8(s.albedo.r),
				G: tcrkaToU8(s.albedo.g),
				B: tcrkaToU8(s.albedo.b),
				A: 255,
			})
			ru := tcrkaToU8(s.roughness)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ru, G: ru, B: ru, A: 255})
			au := tcrkaToU8(s.ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: au, G: au, B: au, A: 255})
			hu := tcrkaToU8(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hu, G: hu, B: hu, A: 255})

			sumLuma += 0.2126*s.albedo.r + 0.7152*s.albedo.g + 0.0722*s.albedo.b
			sumRough += s.roughness
			sumAO += s.ao
			sumHeight += s.height
		}
	}

	normalStrengthX := tcrkaNormalStrength(opts.Style, w, opts.Repeat)
	normalStrengthY := tcrkaNormalStrength(opts.Style, h, opts.Repeat)
	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			hTL := heights[ym*w+xm]
			hTC := heights[ym*w+x]
			hTR := heights[ym*w+xp]
			hML := heights[y*w+xm]
			hMR := heights[y*w+xp]
			hBL := heights[yp*w+xm]
			hBC := heights[yp*w+x]
			hBR := heights[yp*w+xp]

			dX := (hTR + 2.0*hMR + hBR) - (hTL + 2.0*hML + hBL)
			dY := (hBL + 2.0*hBC + hBR) - (hTL + 2.0*hTC + hTR)

			idx := y*w + x
			nx := -(dX*normalStrengthX + slopesX[idx])
			ny := -(dY*normalStrengthY + slopesY[idx])
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tcrkaToU8(nx*0.5 + 0.5),
				G: tcrkaToU8(ny*0.5 + 0.5),
				B: tcrkaToU8(math.Max(0.502, nz*0.5+0.5)),
				A: 255,
			})
		}
	}

	total := float64(w * h)
	return tcrkaMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		ao:               aoImg,
		height:           heightImg,
		meanLuminance:    sumLuma / total,
		meanRoughness:    sumRough / total,
		meanAO:           sumAO / total,
		meanHeight:       sumHeight / total,
		seamlessEdgeDiff: tcrkaMeasureSeamlessDiff(albedoImg),
	}
}

func tcrkaNormalStrength(style tcrkaStyle, size, repeat int) float64 {
	scale := float64(size) / 256.0
	if scale < 0.5 {
		scale = 0.5
	}
	repFactor := math.Sqrt(float64(repeat) / 4.0)
	if repFactor < 0.7 {
		repFactor = 0.7
	}
	switch style {
	case tcrkaStylePatched:
		return 1.65 * scale * repFactor
	case tcrkaStyleWet:
		return 1.15 * scale * repFactor
	default:
		return 1.45 * scale * repFactor
	}
}

func tcrkaEvalPixel(u, v float64, opts tcrkaOptions) tcrkaSample {
	u = tcrkaWrap01(u)
	v = tcrkaWrap01(v)

	var s tcrkaSample
	switch opts.Style {
	case tcrkaStylePatched:
		s = tcrkaEvalPatched(u, v, opts)
	case tcrkaStyleWet:
		s = tcrkaEvalWet(u, v, opts)
	default:
		s = tcrkaEvalTarSeal(u, v, opts)
	}

	if opts.TintActive {
		s.albedo = tcrkaApplyTint(s.albedo, opts.TintRGB, opts.Style)
	}

	s.albedo.r = tcrkaClamp01(s.albedo.r)
	s.albedo.g = tcrkaClamp01(s.albedo.g)
	s.albedo.b = tcrkaClamp01(s.albedo.b)
	s.height = tcrkaClamp01(s.height)
	s.roughness = tcrkaClamp(s.roughness, 0.04, 0.98)
	s.ao = tcrkaClamp(s.ao, 0.12, 1.0)
	return s
}

// tcrkaEvalTarSeal renders sun-bleached cracked highway asphalt with glossy black bitumen tar snakes.
func tcrkaEvalTarSeal(u, v float64, opts tcrkaOptions) tcrkaSample {
	rep := opts.Repeat
	wear := opts.Wear
	seed := uint64(opts.Seed)

	// Macro sun-bleaching & subtle highway tire-track wear bands along v.
	macro := tcrkaFBMPeriodic(u, v, rep, rep, 4, seed+11)
	tireWave := 0.5 + 0.5*math.Sin(u*2.0*math.Pi*2.0+tcrkaFBMPeriodic(u, v, 2, 2, 2, seed+17)*0.45)
	tireBand := tcrkaSmoothstep(0.55, 0.92, tireWave)

	// Fine mineral aggregate grit (dual-scale crushed stone flecks).
	aggFreq := tcrkaClampInt(rep*14, 16, 192)
	aggCell := tcrkaWorleyPeriodic(u, v, aggFreq, aggFreq, seed+31)
	aggTone := tcrkaHashFloat(aggCell.id ^ 0x9e3779b97f4a7c15)
	aggStone := tcrkaSmoothstep(0.62, 0.18, aggCell.f1)
	microGrit := tcrkaFBMPeriodic(u, v, tcrkaClampInt(rep*18, 24, 256), tcrkaClampInt(rep*18, 24, 256), 3, seed+47)

	// Domain-warped primary crack network (alligator & longitudinal highway fractures).
	warpScale := 0.045 / float64(rep)
	wx := (tcrkaFBMPeriodic(u, v, rep*2, rep*2, 3, seed+61) - 0.5) * 2.0 * warpScale * float64(rep)
	wy := (tcrkaFBMPeriodic(u, v, rep*2, rep*2, 3, seed+73) - 0.5) * 2.0 * warpScale * float64(rep)
	wu := tcrkaWrap01(u + wx)
	wv := tcrkaWrap01(v + wy)

	primaryCrackCell := tcrkaWorleyPeriodic(wu, wv, rep, rep, seed+89)
	// Modulate crack width along the fracture so cracks pinch and widen naturally.
	widthMod := 0.65 + 0.70*tcrkaFBMPeriodic(u, v, rep*3, rep*3, 3, seed+101)
	crackThresh := (0.045 + 0.065*wear) * widthMod
	primaryCrack := 1.0 - tcrkaSmoothstep(crackThresh*0.25, crackThresh, primaryCrackCell.edge)

	// Tar-sealant ribbons ("tar snakes") extruded over primary cracks.
	tarRibbonWidth := crackThresh * (2.35 + 0.45*widthMod)
	tarJitter := (tcrkaFBMPeriodic(u, v, rep*5, rep*5, 2, seed+113) - 0.5) * 0.018
	tarDist := primaryCrackCell.edge + tarJitter
	tarMask := 1.0 - tcrkaSmoothstep(tarRibbonWidth*0.58, tarRibbonWidth, tarDist)
	// Sealant covers most primary fractures; wear leaves some segments unsealed or weathered.
	sealCoverage := tcrkaFBMPeriodic(u, v, rep*2, rep*2, 3, seed+127)
	tarApplied := tcrkaSmoothstep(0.22+0.25*wear, 0.48+0.20*wear, sealCoverage)
	tarSnake := tarMask * tarApplied

	// Secondary fine unsealed alligator hairline cracks (stronger with wear).
	secFreq := tcrkaClampInt(rep*2, 2, 128)
	swx := (tcrkaFBMPeriodic(u, v, secFreq*2, secFreq*2, 2, seed+139) - 0.5) * 0.06
	swy := (tcrkaFBMPeriodic(u, v, secFreq*2, secFreq*2, 2, seed+151) - 0.5) * 0.06
	secCell := tcrkaWorleyPeriodic(tcrkaWrap01(u+swx), tcrkaWrap01(v+swy), secFreq, secFreq, seed+163)
	secThresh := 0.022 + 0.055*wear
	secCrack := (1.0 - tcrkaSmoothstep(secThresh*0.2, secThresh, secCell.edge)) * (0.35 + 0.65*wear)
	// Suppress secondary crack directly under thick fresh tar.
	secCrack *= (1.0 - tarSnake*0.85)

	// Raveled aggregate spalling along unsealed cracks and high-wear zones.
	ravelZone := tcrkaClamp01(primaryCrack*(1.0-tarSnake)*1.1 + secCrack*0.9)
	ravelPit := ravelZone * tcrkaSmoothstep(0.35, 0.78, microGrit) * (0.4 + 0.6*wear)

	// Sun-bleached aged highway asphalt base color (light-to-mid oxidized warm gray).
	baseGray := 0.34 + 0.09*macro - 0.045*tireBand
	baseCol := tcrkaRGB{
		r: baseGray + 0.012,
		g: baseGray + 0.008,
		b: baseGray + 0.002,
	}

	// Mineral stone flecks: quartz (pale), granite (mid-warm), basalt (dark).
	var stoneCol tcrkaRGB
	if aggTone > 0.78 {
		stoneCol = tcrkaRGB{0.62, 0.60, 0.56}
	} else if aggTone < 0.25 {
		stoneCol = tcrkaRGB{0.16, 0.16, 0.18}
	} else {
		g := 0.30 + 0.22*aggTone
		stoneCol = tcrkaRGB{g + 0.01, g, g - 0.005}
	}
	col := tcrkaLerpRGB(baseCol, stoneCol, aggStone*0.42)
	// Dust and fine grit modulation.
	col = tcrkaScaleRGB(col, 0.90+0.20*microGrit)

	// Unsealed fracture crevices are deep dark shadow with dusty edges.
	openCrack := tcrkaClamp01(primaryCrack*(1.0-tarSnake) + secCrack*0.85)
	crackCol := tcrkaRGB{0.07, 0.07, 0.08}
	col = tcrkaLerpRGB(col, crackCol, openCrack*0.88)

	// Exposed raveled aggregate under spalled edges is slightly warmer/grittier.
	col = tcrkaLerpRGB(col, tcrkaRGB{0.25, 0.23, 0.21}, ravelPit*0.55)

	// Glossy black bitumen tar snake overlay.
	tarSheen := tcrkaFBMPeriodic(u, v, rep*6, rep*6, 2, seed+179)
	tarCol := tcrkaRGB{
		r: 0.045 + 0.025*tarSheen,
		g: 0.046 + 0.025*tarSheen,
		b: 0.052 + 0.028*tarSheen,
	}
	col = tcrkaLerpRGB(col, tarCol, tarSnake*0.94)

	// Height: aggregate pebbles + slightly raised tar snake mound - recessed open cracks & ravel pits.
	tarCrown := tarSnake * (0.14 + 0.04*tarSheen)
	height := 0.56 + 0.06*(macro-0.5) + 0.075*aggStone + 0.04*(microGrit-0.5)
	height += tarCrown
	height -= openCrack * (0.34 + 0.10*wear)
	height -= ravelPit * 0.14

	// Roughness: sun-bleached asphalt is matte-rough (0.76-0.90), tire tracks slightly smoother,
	// tar snakes are noticeably smoother/semi-glossy (0.20-0.34), cracks are very rough (0.94).
	rough := 0.80 + 0.08*(1.0-macro) - 0.07*tireBand + 0.06*(microGrit-0.5) + 0.04*wear
	rough = tcrkaLerp(rough, 0.24+0.09*tarSheen, tarSnake)
	rough = tcrkaLerp(rough, 0.95, openCrack*0.85)
	rough = tcrkaLerp(rough, 0.92, ravelPit*0.7)

	// AO: deep occlusion in open cracks and raveled cavities, subtle contact shadow at tar edges.
	tarEdge := tarSnake * (1.0 - tarSnake) * 4.0
	ao := 0.92 + 0.06*aggStone - 0.05*(1.0-microGrit)
	ao -= openCrack * 0.62
	ao -= ravelPit * 0.25
	ao -= tarEdge * 0.10

	return tcrkaSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		ao:        ao,
	}
}

// tcrkaEvalPatched renders freshly patched urban street asphalt with coarse aggregate gravel and seam joints.
func tcrkaEvalPatched(u, v float64, opts tcrkaOptions) tcrkaSample {
	rep := opts.Repeat
	wear := opts.Wear
	seed := uint64(opts.Seed)

	// Domain-warped cellular patch layout (irregular rectangular/polygonal cold-patch repairs).
	patchFreq := tcrkaClampInt(rep, 1, 32)
	pwx := (tcrkaFBMPeriodic(u, v, patchFreq*2, patchFreq*2, 3, seed+211) - 0.5) * 0.12
	pwy := (tcrkaFBMPeriodic(u, v, patchFreq*2, patchFreq*2, 3, seed+223) - 0.5) * 0.12
	patchCell := tcrkaWorleyPeriodic(tcrkaWrap01(u+pwx), tcrkaWrap01(v+pwy), patchFreq, patchFreq, seed+239)
	patchHash := tcrkaHashFloat(patchCell.id ^ 0x517cc1b727220a95)

	// Roughly 40-50% of cells are fresh asphalt patches; others are older weathered street pavement.
	isFreshPatch := 0.0
	if patchHash > 0.54 {
		isFreshPatch = 1.0
	}
	// Soft-sharp seam edge between old street and fresh patch.
	seamDist := patchCell.edge
	seamJoint := 1.0 - tcrkaSmoothstep(0.012, 0.055+0.025*wear, seamDist)
	patchMask := isFreshPatch * tcrkaSmoothstep(0.018, 0.052, seamDist)

	// Coarse crushed aggregate gravel (prominent in fresh patches and exposed in raveled potholes).
	coarseFreq := tcrkaClampInt(rep*11, 14, 160)
	coarseAgg := tcrkaWorleyPeriodic(u, v, coarseFreq, coarseFreq, seed+251)
	coarseTone := tcrkaHashFloat(coarseAgg.id ^ 0x2545f4914f6cdd1d)
	coarseStone := tcrkaSmoothstep(0.68, 0.16, coarseAgg.f1)

	fineFreq := tcrkaClampInt(rep*22, 24, 256)
	fineGrit := tcrkaFBMPeriodic(u, v, fineFreq, fineFreq, 3, seed+263)
	macro := tcrkaFBMPeriodic(u, v, rep*2, rep*2, 4, seed+277)

	// Cracks and shallow pothole raveling primarily in older asphalt and along patch seams.
	cwx := (tcrkaFBMPeriodic(u, v, rep*3, rep*3, 2, seed+293) - 0.5) * 0.07
	cwy := (tcrkaFBMPeriodic(u, v, rep*3, rep*3, 2, seed+307) - 0.5) * 0.07
	crackCell := tcrkaWorleyPeriodic(tcrkaWrap01(u+cwx), tcrkaWrap01(v+cwy), rep*2, rep*2, seed+317)
	crackThresh := 0.028 + 0.060*wear
	oldCrack := (1.0 - tcrkaSmoothstep(crackThresh*0.2, crackThresh, crackCell.edge)) * (1.0 - patchMask*0.85)

	// Shallow pothole / aggregate raveling pockets driven by wear.
	potholeNoise := tcrkaFBMPeriodic(u, v, rep*2, rep*2, 3, seed+331)
	potholeMask := tcrkaSmoothstep(0.76-0.28*wear, 0.90-0.22*wear, potholeNoise) * (1.0 - patchMask*0.75) * wear

	// Older weathered urban asphalt: medium-dark dusty gray.
	oldBase := 0.27 + 0.07*macro
	oldCol := tcrkaRGB{oldBase + 0.008, oldBase + 0.006, oldBase + 0.004}

	// Fresh hot-mix patch: deep charcoal-black bitumen with crisp light/dark crushed gravel.
	freshBase := 0.11 + 0.035*macro
	freshCol := tcrkaRGB{freshBase, freshBase + 0.002, freshBase + 0.006}

	col := tcrkaLerpRGB(oldCol, freshCol, patchMask)

	// Aggregate stone flecks: sharp contrast against fresh black bitumen, muted on old road.
	var gravelCol tcrkaRGB
	if coarseTone > 0.72 {
		gravelCol = tcrkaRGB{0.56, 0.55, 0.52}
	} else if coarseTone > 0.35 {
		v0 := 0.28 + 0.20*coarseTone
		gravelCol = tcrkaRGB{v0, v0 - 0.004, v0 - 0.008}
	} else {
		gravelCol = tcrkaRGB{0.14, 0.15, 0.17}
	}
	aggStrength := tcrkaLerp(0.38, 0.52, patchMask)
	col = tcrkaLerpRGB(col, gravelCol, coarseStone*aggStrength)
	col = tcrkaScaleRGB(col, 0.88+0.24*fineGrit)

	// Loose gravel & dusty brown-gray grit inside raveled potholes.
	potholeCol := tcrkaLerpRGB(tcrkaRGB{0.22, 0.20, 0.18}, gravelCol, coarseStone*0.65)
	col = tcrkaLerpRGB(col, potholeCol, potholeMask*0.80)

	// Tack-coat black tar along patch seam joints and dark shadow inside cracks.
	col = tcrkaLerpRGB(col, tcrkaRGB{0.05, 0.05, 0.06}, seamJoint*0.78)
	col = tcrkaLerpRGB(col, tcrkaRGB{0.06, 0.06, 0.07}, oldCrack*0.86)

	// Height: fresh patch slightly proud (+0.05), coarse stones pop strongly, seams/cracks/potholes recessed.
	height := 0.52 + 0.05*patchMask + 0.05*(macro-0.5)
	height += coarseStone * tcrkaLerp(0.08, 0.13, patchMask)
	height += 0.045 * (fineGrit - 0.5)
	height -= seamJoint * 0.16
	height -= oldCrack * (0.28 + 0.08*wear)
	height -= potholeMask * (0.24 + 0.10*(1.0-coarseStone))

	// Roughness: fresh patch bitumen is slightly less matte (0.58-0.70), old street is rougher (0.78-0.88),
	// tack-coat seam is smoother (0.38), raveled potholes and cracks are very rough (0.93).
	rough := tcrkaLerp(0.82, 0.62, patchMask) + 0.08*(fineGrit-0.5) + 0.05*wear
	rough = tcrkaLerp(rough, 0.40, seamJoint*0.65)
	rough = tcrkaLerp(rough, 0.94, oldCrack*0.85)
	rough = tcrkaLerp(rough, 0.93, potholeMask*0.80)

	// AO: crisp crevices around coarse gravel, recessed patch seams, cracks, and pothole walls.
	ao := 0.90 + 0.08*coarseStone - 0.06*(1.0-fineGrit)
	ao -= seamJoint * 0.34
	ao -= oldCrack * 0.55
	ao -= potholeMask * 0.42

	return tcrkaSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		ao:        ao,
	}
}

// tcrkaEvalWet renders rain-dampened parking lot tarmac with standing puddles and iridescent oil sheen.
func tcrkaEvalWet(u, v float64, opts tcrkaOptions) tcrkaSample {
	rep := opts.Repeat
	wear := opts.Wear
	seed := uint64(opts.Seed)

	// Macro parking-lot drainage undulation & puddle basins.
	basin := tcrkaFBMPeriodic(u, v, rep, rep, 4, seed+401)
	micro := tcrkaFBMPeriodic(u, v, tcrkaClampInt(rep*16, 20, 224), tcrkaClampInt(rep*16, 20, 224), 3, seed+419)

	// Fine mineral grit of damp tarmac.
	aggFreq := tcrkaClampInt(rep*14, 16, 192)
	aggCell := tcrkaWorleyPeriodic(u, v, aggFreq, aggFreq, seed+433)
	aggTone := tcrkaHashFloat(aggCell.id ^ 0x6c62272e07bb0142)
	aggStone := tcrkaSmoothstep(0.64, 0.18, aggCell.f1)

	// Domain-warped tarmac cracks that channel rainwater.
	cwx := (tcrkaFBMPeriodic(u, v, rep*2, rep*2, 3, seed+449) - 0.5) * 0.08
	cwy := (tcrkaFBMPeriodic(u, v, rep*2, rep*2, 3, seed+461) - 0.5) * 0.08
	crackCell := tcrkaWorleyPeriodic(tcrkaWrap01(u+cwx), tcrkaWrap01(v+cwy), rep, rep, seed+479)
	crackThresh := 0.032 + 0.055*wear
	crackMask := 1.0 - tcrkaSmoothstep(crackThresh*0.22, crackThresh, crackCell.edge)

	// Tarmac surface height before water leveling.
	rawHeight := 0.54 + 0.18*(basin-0.5) + 0.075*aggStone + 0.04*(micro-0.5) - crackMask*(0.24+0.08*wear)

	// Standing water level: higher wear deepens ruts & puddles slightly.
	waterLevel := 0.505 + 0.035*wear
	waterDepth := waterLevel - rawHeight
	puddleMask := tcrkaSmoothstep(-0.015, 0.028, waterDepth)
	dampRim := tcrkaSmoothstep(-0.085, 0.010, waterDepth)

	// Iridescent petroleum / motor-oil sheen swirling inside puddles.
	owx := (tcrkaFBMPeriodic(u, v, rep*2, rep*2, 3, seed+491) - 0.5) * 0.16
	owy := (tcrkaFBMPeriodic(u, v, rep*2, rep*2, 3, seed+503) - 0.5) * 0.16
	oilRegion := tcrkaFBMPeriodic(tcrkaWrap01(u+owx), tcrkaWrap01(v+owy), rep*2, rep*2, 3, seed+521)
	oilMask := tcrkaSmoothstep(0.50, 0.72, oilRegion) * puddleMask

	// Thin-film interference rainbow phase.
	filmPhase := oilRegion*11.0 + tcrkaFBMPeriodic(u, v, rep*4, rep*4, 2, seed+541)*3.2
	iridCol := tcrkaRGB{
		r: 0.24 + 0.18*math.Cos(filmPhase),
		g: 0.24 + 0.18*math.Cos(filmPhase+2.0943951),
		b: 0.28 + 0.20*math.Cos(filmPhase+4.1887902),
	}

	// Wet tarmac is much darker and slightly cooler than dry sun-bleached asphalt.
	dryBase := 0.20 + 0.05*basin
	wetBase := 0.085 + 0.025*basin
	baseVal := tcrkaLerp(dryBase, wetBase, dampRim)
	col := tcrkaRGB{baseVal, baseVal + 0.004, baseVal + 0.010}

	// Damp mineral flecks (muted when submerged in puddles).
	var stoneCol tcrkaRGB
	if aggTone > 0.76 {
		stoneCol = tcrkaRGB{0.34, 0.35, 0.37}
	} else {
		g := 0.12 + 0.14*aggTone
		stoneCol = tcrkaRGB{g, g + 0.004, g + 0.008}
	}
	col = tcrkaLerpRGB(col, stoneCol, aggStone*(0.36*(1.0-0.65*puddleMask)))
	col = tcrkaScaleRGB(col, 0.90+0.20*micro)

	// Water-filled cracks darken sharply.
	col = tcrkaLerpRGB(col, tcrkaRGB{0.035, 0.040, 0.048}, crackMask*0.85)

	// Blend subtle iridescent oil sheen over puddle surfaces.
	col = tcrkaLerpRGB(col, iridCol, oilMask*0.42)

	// Standing water flattens micro-relief to the water plane.
	height := tcrkaLerp(rawHeight, waterLevel, puddleMask*0.88)

	// Roughness: standing puddles are mirror-smooth (0.05-0.11), damp rims are glossy-satin (0.24-0.38),
	// higher exposed damp peaks stay moderately rough (0.48-0.62).
	rough := tcrkaLerp(0.56+0.08*(1.0-micro), 0.28+0.06*(1.0-micro), dampRim)
	rough = tcrkaLerp(rough, 0.065+0.035*oilMask, puddleMask)
	rough = tcrkaLerp(rough, 0.35, crackMask*(1.0-puddleMask)*0.6)

	// AO: water-filled cracks still carry recessed occlusion, puddle flats open up cleanly.
	ao := 0.88 + 0.07*aggStone*(1.0-puddleMask) + 0.06*puddleMask
	ao -= crackMask * 0.48

	return tcrkaSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		ao:        ao,
	}
}

func tcrkaApplyTint(base, tint tcrkaRGB, style tcrkaStyle) tcrkaRGB {
	luma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tinted := tcrkaRGB{
		r: luma * (0.35 + 1.35*tint.r),
		g: luma * (0.35 + 1.35*tint.g),
		b: luma * (0.35 + 1.35*tint.b),
	}
	mix := 0.58
	if style == tcrkaStyleWet {
		mix = 0.50
	}
	return tcrkaLerpRGB(base, tinted, mix)
}

func tcrkaMeasureSeamlessDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0.0
	for y := 0; y < h; y++ {
		iL := y*img.Stride + 0
		iR := y*img.Stride + (w-1)*4
		sum += math.Abs(float64(img.Pix[iL])-float64(img.Pix[iR])) / 255.0
		sum += math.Abs(float64(img.Pix[iL+1])-float64(img.Pix[iR+1])) / 255.0
		sum += math.Abs(float64(img.Pix[iL+2])-float64(img.Pix[iR+2])) / 255.0
		count += 3.0
	}
	for x := 0; x < w; x++ {
		iT := 0*img.Stride + x*4
		iB := (h-1)*img.Stride + x*4
		sum += math.Abs(float64(img.Pix[iT])-float64(img.Pix[iB])) / 255.0
		sum += math.Abs(float64(img.Pix[iT+1])-float64(img.Pix[iB+1])) / 255.0
		sum += math.Abs(float64(img.Pix[iT+2])-float64(img.Pix[iB+2])) / 255.0
		count += 3.0
	}
	return sum / count
}

func tcrkaFBMPeriodic(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, amp, norm float64
	amp = 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * tcrkaValueNoisePeriodic(u, v, fx, fy, seed+uint64(i)*1013)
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

func tcrkaValueNoisePeriodic(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	x0 := tcrkaWrapInt(ix, px)
	x1 := tcrkaWrapInt(ix+1, px)
	y0 := tcrkaWrapInt(iy, py)
	y1 := tcrkaWrapInt(iy+1, py)

	v00 := tcrkaHashFloat(tcrkaHash2D(x0, y0, seed))
	v10 := tcrkaHashFloat(tcrkaHash2D(x1, y0, seed))
	v01 := tcrkaHashFloat(tcrkaHash2D(x0, y1, seed))
	v11 := tcrkaHashFloat(tcrkaHash2D(x1, y1, seed))

	nx0 := v00 + (v10-v00)*sx
	nx1 := v01 + (v11-v01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tcrkaWorleyPeriodic(u, v float64, px, py int, seed uint64) tcrkaWorleyRes {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	f1 := 1e9
	f2 := 1e9
	var bestID uint64

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := tcrkaWrapInt(ix+dx, px)
			cy := tcrkaWrapInt(iy+dy, py)
			h := tcrkaHash2D(cx, cy, seed)
			ox := 0.12 + 0.76*tcrkaHashFloat(h)
			oy := 0.12 + 0.76*tcrkaHashFloat(tcrkaMix64(h^0x9e3779b97f4a7c15))

			rx := float64(dx) + ox - fx
			ry := float64(dy) + oy - fy
			d := math.Hypot(rx, ry)
			if d < f1 {
				f2 = f1
				f1 = d
				bestID = h
			} else if d < f2 {
				f2 = d
			}
		}
	}

	return tcrkaWorleyRes{
		f1:   f1,
		f2:   f2,
		edge: f2 - f1,
		id:   bestID,
	}
}

func tcrkaHash2D(x, y int, seed uint64) uint64 {
	h := seed ^ (uint64(uint32(x)) * 0x9e3779b185ebca87) ^ (uint64(uint32(y)) * 0xc2b2ae3d27d4eb4f)
	return tcrkaMix64(h)
}

func tcrkaMix64(z uint64) uint64 {
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func tcrkaHashFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tcrkaWrap01(v float64) float64 {
	v = v - math.Floor(v)
	if v >= 1.0 || v < 0.0 {
		return 0.0
	}
	return v
}

func tcrkaWrapInt(i, n int) int {
	r := i % n
	if r < 0 {
		r += n
	}
	return r
}

func tcrkaClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tcrkaClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcrkaClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tcrkaLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcrkaLerpRGB(a, b tcrkaRGB, t float64) tcrkaRGB {
	return tcrkaRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcrkaScaleRGB(c tcrkaRGB, s float64) tcrkaRGB {
	return tcrkaRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tcrkaSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcrkaClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tcrkaToU8(v float64) uint8 {
	v = tcrkaClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tcrkaRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}

func tcrkaCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be in %d..%d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcrkaCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be in %g..%g, got %g", name, lo, hi, v)
	}
	return nil
}
