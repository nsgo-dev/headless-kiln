package texca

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

var TexcarbonweaveCommand = &clikit.Command{
	Name:    "texcarbonweave",
	Summary: "Generate seamless procedural glossy 2x2 twill carbon-fiber, Kevlar-carbon hybrid, and forged chopped-tow carbon PBR textures",
	Define:  tcbwvDefine,
}

const (
	tcbwvMinSize       = 16
	tcbwvMaxSize       = 4096
	tcbwvDefaultSize   = 512
	tcbwvMinRepeat     = 1
	tcbwvMaxRepeat     = 64
	tcbwvDefaultRepeat = 8
	tcbwvMinWear       = 0.0
	tcbwvMaxWear       = 1.0
	tcbwvDefaultWear   = 0.15
	tcbwvDefaultSeed   = int64(42)
)

type tcbwvStyle string

const (
	tcbwvStyleTwill  tcbwvStyle = "twill"
	tcbwvStyleKevlar tcbwvStyle = "kevlar"
	tcbwvStyleForged tcbwvStyle = "forged"
)

type tcbwvRGB struct {
	r, g, b float64
}

type tcbwvOptions struct {
	Size       int
	Repeat     int
	Style      tcbwvStyle
	TintName   string
	TintRGB    tcbwvRGB
	TintActive bool
	Wear       float64
	Seed       int64
}

type tcbwvPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tcbwvReport struct {
	Output           string  `json:"output"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size"`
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

type tcbwvResult struct {
	clikit.Result
	tcbwvReport
}

type tcbwvMaps struct {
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

type tcbwvSample struct {
	albedo    tcbwvRGB
	height    float64
	roughness float64
	ao        float64
	slopeX    float64
	slopeY    float64
}

type tcbwvFlake struct {
	cx, cy     float64
	cosA, sinA float64
	angle      float64
	halfLen    float64
	halfWid    float64
	elev       float64
	glint      float64
	irid       float64
	tone       float64
	phase      float64
	freq       float64
}

func tcbwvListStyles() []string {
	return []string{
		string(tcbwvStyleTwill),
		string(tcbwvStyleKevlar),
		string(tcbwvStyleForged),
	}
}

func tcbwvParseStyle(raw string) (tcbwvStyle, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(tcbwvStyleTwill):
		return tcbwvStyleTwill, nil
	case string(tcbwvStyleKevlar):
		return tcbwvStyleKevlar, nil
	case string(tcbwvStyleForged):
		return tcbwvStyleForged, nil
	default:
		return "", fmt.Errorf("unknown style %q (want one of: %s)", raw, strings.Join(tcbwvListStyles(), ", "))
	}
}

func tcbwvParseTint(raw string) (string, tcbwvRGB, bool, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "", "none":
		return "none", tcbwvRGB{}, false, nil
	case "charcoal":
		return "charcoal", tcbwvRGB{0.34, 0.36, 0.40}, true, nil
	case "red", "crimson":
		return s, tcbwvRGB{0.78, 0.12, 0.14}, true, nil
	case "blue", "cobalt":
		return s, tcbwvRGB{0.12, 0.34, 0.82}, true, nil
	case "gold":
		return "gold", tcbwvRGB{0.84, 0.64, 0.16}, true, nil
	case "green", "emerald":
		return s, tcbwvRGB{0.12, 0.62, 0.30}, true, nil
	}

	hex := strings.TrimPrefix(s, "#")
	if len(hex) == 6 {
		rv, errR := strconv.ParseUint(hex[0:2], 16, 8)
		gv, errG := strconv.ParseUint(hex[2:4], 16, 8)
		bv, errB := strconv.ParseUint(hex[4:6], 16, 8)
		if errR == nil && errG == nil && errB == nil {
			return "#" + hex, tcbwvRGB{
				r: float64(rv) / 255.0,
				g: float64(gv) / 255.0,
				b: float64(bv) / 255.0,
			}, true, nil
		}
	}

	return "", tcbwvRGB{}, false, fmt.Errorf("invalid tint %q (want none, charcoal, red, blue, gold, green, or #RRGGBB)", raw)
}

func tcbwvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		styleStr string
		size     int
		repeat   int
		tintStr  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output directory, file prefix, or albedo PNG `path` for the 5-map PBR set (required)")
	fs.StringVar(&styleStr, "style", string(tcbwvStyleTwill), "carbon-fiber composite `style` ("+strings.Join(tcbwvListStyles(), ", ")+")")
	fs.IntVar(&size, "size", tcbwvDefaultSize, fmt.Sprintf("square texture resolution in `pixels` (%d..%d)", tcbwvMinSize, tcbwvMaxSize))
	fs.IntVar(&repeat, "repeat", tcbwvDefaultRepeat, fmt.Sprintf("weave or chopped-tow pattern `repeat` count per tile (%d..%d)", tcbwvMinRepeat, tcbwvMaxRepeat))
	fs.StringVar(&tintStr, "tint", "none", "optional clearcoat or resin `tint` (none, charcoal, red, blue, gold, green, or #RRGGBB)")
	fs.Float64Var(&wear, "wear", tcbwvDefaultWear, fmt.Sprintf("clearcoat micro-scratch, scuffing, and resin-haze `wear` (%g..%g)", tcbwvMinWear, tcbwvMaxWear))
	fs.Int64Var(&seed, "seed", tcbwvDefaultSeed, "deterministic integer `seed` for filament, flake, and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex carbonweave takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen tex carbonweave requires -o <path>")
		}

		style, err := tcbwvParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := tcbwvCheckIntRange("size", size, tcbwvMinSize, tcbwvMaxSize); err != nil {
			return err
		}
		if err := tcbwvCheckIntRange("repeat", repeat, tcbwvMinRepeat, tcbwvMaxRepeat); err != nil {
			return err
		}
		tintName, tintRGB, tintActive, err := tcbwvParseTint(tintStr)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}
		if err := tcbwvCheckFloatRange("wear", wear, tcbwvMinWear, tcbwvMaxWear); err != nil {
			return err
		}

		opts := tcbwvOptions{
			Size:       size,
			Repeat:     repeat,
			Style:      style,
			TintName:   tintName,
			TintRGB:    tintRGB,
			TintActive: tintActive,
			Wear:       wear,
			Seed:       seed,
		}

		maps := tcbwvSynthesize(opts)
		paths := tcbwvResolvePaths(outPath)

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
			if err := tcbwvWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		report := tcbwvReport{
			Output:           outPath,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Size:             opts.Size,
			Style:            string(opts.Style),
			Repeat:           opts.Repeat,
			Tint:             opts.TintName,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    tcbwvRound4(maps.meanLuminance),
			MeanRoughness:    tcbwvRound4(maps.meanRoughness),
			MeanAO:           tcbwvRound4(maps.meanAO),
			MeanHeight:       tcbwvRound4(maps.meanHeight),
			SeamlessEdgeDiff: tcbwvRound4(maps.seamlessEdgeDiff),
		}

		doc := tcbwvResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texcarbonweave"},
			tcbwvReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Size, opts.Size, opts.Style, opts.Repeat, opts.TintName, opts.Wear, opts.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcbwvResolvePaths(outPath string) tcbwvPaths {
	isDir := strings.HasSuffix(outPath, string(os.PathSeparator)) || strings.HasSuffix(outPath, "/")
	if !isDir {
		if info, err := os.Stat(outPath); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tcbwvPaths{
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
	return tcbwvPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tcbwvWritePNG(path string, img *image.NRGBA) error {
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

func tcbwvSynthesize(opts tcbwvOptions) tcbwvMaps {
	n := opts.Size
	rect := image.Rect(0, 0, n, n)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	heights := make([]float64, n*n)
	slopesX := make([]float64, n*n)
	slopesY := make([]float64, n*n)

	var sumLuma, sumRough, sumAO, sumHeight float64
	invN := 1.0 / float64(n)

	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) * invN
		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) * invN
			s := tcbwvEvalPixel(u, v, opts)

			idx := y*n + x
			heights[idx] = s.height
			slopesX[idx] = s.slopeX
			slopesY[idx] = s.slopeY

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tcbwvToU8(s.albedo.r),
				G: tcbwvToU8(s.albedo.g),
				B: tcbwvToU8(s.albedo.b),
				A: 255,
			})
			ru := tcbwvToU8(s.roughness)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ru, G: ru, B: ru, A: 255})
			au := tcbwvToU8(s.ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: au, G: au, B: au, A: 255})
			hu := tcbwvToU8(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hu, G: hu, B: hu, A: 255})

			sumLuma += 0.2126*s.albedo.r + 0.7152*s.albedo.g + 0.0722*s.albedo.b
			sumRough += s.roughness
			sumAO += s.ao
			sumHeight += s.height
		}
	}

	normalStrength := tcbwvNormalStrength(opts.Style, n, opts.Repeat)
	for y := 0; y < n; y++ {
		ym := (y - 1 + n) % n
		yp := (y + 1) % n
		for x := 0; x < n; x++ {
			xm := (x - 1 + n) % n
			xp := (x + 1) % n

			hTL := heights[ym*n+xm]
			hTC := heights[ym*n+x]
			hTR := heights[ym*n+xp]
			hML := heights[y*n+xm]
			hMR := heights[y*n+xp]
			hBL := heights[yp*n+xm]
			hBC := heights[yp*n+x]
			hBR := heights[yp*n+xp]

			dX := (hTR + 2.0*hMR + hBR) - (hTL + 2.0*hML + hBL)
			dY := (hBL + 2.0*hBC + hBR) - (hTL + 2.0*hTC + hTR)

			idx := y*n + x
			nx := -(dX*normalStrength + slopesX[idx])
			ny := -(dY*normalStrength + slopesY[idx])
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tcbwvToU8(nx*0.5 + 0.5),
				G: tcbwvToU8(ny*0.5 + 0.5),
				B: tcbwvToU8(math.Max(0.502, nz*0.5+0.5)),
				A: 255,
			})
		}
	}

	total := float64(n * n)
	return tcbwvMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		ao:               aoImg,
		height:           heightImg,
		meanLuminance:    sumLuma / total,
		meanRoughness:    sumRough / total,
		meanAO:           sumAO / total,
		meanHeight:       sumHeight / total,
		seamlessEdgeDiff: tcbwvMeasureSeamlessDiff(albedoImg),
	}
}

func tcbwvNormalStrength(style tcbwvStyle, size, repeat int) float64 {
	scale := float64(size) / 256.0
	if scale < 0.5 {
		scale = 0.5
	}
	repFactor := math.Sqrt(float64(repeat) / 8.0)
	if repFactor < 0.7 {
		repFactor = 0.7
	}
	switch style {
	case tcbwvStyleKevlar:
		return 1.35 * scale / repFactor
	case tcbwvStyleForged:
		return 0.95 * scale / repFactor
	default:
		return 1.15 * scale / repFactor
	}
}

func tcbwvEvalPixel(u, v float64, opts tcbwvOptions) tcbwvSample {
	u = tcbwvWrap01(u)
	v = tcbwvWrap01(v)

	var s tcbwvSample
	switch opts.Style {
	case tcbwvStyleKevlar:
		s = tcbwvEvalKevlar(u, v, opts)
	case tcbwvStyleForged:
		s = tcbwvEvalForged(u, v, opts)
	default:
		s = tcbwvEvalTwill(u, v, opts)
	}

	if opts.TintActive {
		s.albedo = tcbwvApplyTint(s.albedo, opts.TintRGB, opts.Style)
	}
	if opts.Wear > 0 {
		s = tcbwvApplyWear(s, u, v, opts)
	}

	s.albedo.r = tcbwvClamp01(s.albedo.r)
	s.albedo.g = tcbwvClamp01(s.albedo.g)
	s.albedo.b = tcbwvClamp01(s.albedo.b)
	s.height = tcbwvClamp01(s.height)
	s.roughness = tcbwvClamp01(s.roughness)
	s.ao = tcbwvClamp01(s.ao)
	return s
}

// tcbwvEvalTwill evaluates a glossy 2x2 diagonal twill carbon-fiber weave.
func tcbwvEvalTwill(u, v float64, opts tcbwvOptions) tcbwvSample {
	grid := opts.Repeat * 4
	gx := u*float64(grid) + 0.5
	gy := v*float64(grid) + 0.5

	ix := int(math.Floor(gx)) % grid
	if ix < 0 {
		ix += grid
	}
	iy := int(math.Floor(gy)) % grid
	if iy < 0 {
		iy += grid
	}
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	phase := ((ix+iy)%4 + 4) % 4
	isWarp := phase < 2

	// Local coordinates: across in [-1, 1] across tow width, along in [0, 2] over the 2-cell over-span.
	var across, along float64
	var towID int
	if isWarp {
		across = (fx - 0.5) * 2.0
		along = float64(phase) + fy
		towID = ix
	} else {
		across = (fy - 0.5) * 2.0
		along = float64(phase-2) + fx
		towID = iy
	}

	// Super-elliptical tow cross-section with crisp resin gap near |across| -> 1.
	absAcross := math.Abs(across)
	towWidth := 0.91
	crossProfile := 0.0
	if absAcross < towWidth {
		t := absAcross / towWidth
		crossProfile = math.Pow(1.0-t*t, 0.62)
	}

	// Longitudinal arch over the 2-cell over-span, dipping at crossover edges (along=0 and along=2).
	spanArch := math.Sin(along * 0.5 * math.Pi)
	spanArch = math.Pow(math.Max(0.0, spanArch), 0.72)

	towHeight := crossProfile * (0.28 + 0.72*spanArch)
	resinPocket := 1.0 - tcbwvSmoothstep(0.06, 0.34, towHeight)

	// Fine parallel carbon micro-filaments running along the tow axis.
	filFreq := 11.0
	towSeed := tcbwvHashFloat(towID, 0, opts.Seed+101)
	filPhase := (across*0.5 + 0.5) * filFreq * 2.0 * math.Pi
	filFine := 0.5 + 0.5*math.Sin(filPhase+towSeed*6.2831853)
	filSub := 0.5 + 0.5*math.Sin(filPhase*2.0+towSeed*13.7)
	filNoise := tcbwvPeriodicValueNoise(u, v, grid*4, grid*4, opts.Seed+211)
	filament := 0.55*filFine + 0.25*filSub + 0.20*filNoise

	// Subtle per-tow tonal jitter for realism.
	towJitter := (towSeed - 0.5) * 0.032

	// Orthogonal anisotropic filament sheen: warp tows catch cooler specular highlight,
	// weft tows catch deeper graphite shade, modulated by the domed longitudinal arch.
	var baseCol, sheenCol tcbwvRGB
	if isWarp {
		baseCol = tcbwvRGB{0.055, 0.058, 0.064}
		sheenCol = tcbwvRGB{0.235, 0.248, 0.272}
	} else {
		baseCol = tcbwvRGB{0.036, 0.038, 0.042}
		sheenCol = tcbwvRGB{0.145, 0.152, 0.165}
	}

	anisoHighlight := math.Pow(spanArch, 1.35) * (0.42 + 0.58*filament)
	towCol := tcbwvLerpRGB(baseCol, sheenCol, tcbwvClamp01(anisoHighlight+towJitter))

	// Deep epoxy resin pocket color between crossing tows.
	resinCol := tcbwvRGB{0.018, 0.020, 0.024}
	col := tcbwvLerpRGB(towCol, resinCol, resinPocket)

	// Height combines macro weave arch + micro-filament ribbing.
	height := tcbwvClamp01(0.08 + 0.84*towHeight + 0.05*(filament-0.5)*(1.0-resinPocket))

	// Crisp tow-crossover ambient occlusion.
	crossoverCrevice := 1.0 - spanArch
	ao := tcbwvClamp01(1.0 - 0.62*resinPocket - 0.24*crossoverCrevice*(1.0-resinPocket) - 0.06*(1.0-filament))

	// Glossy clearcoat epoxy finish: low roughness on tow crowns, slightly higher in micro-filaments/crevices.
	microResinNoise := tcbwvPeriodicFBM(u, v, opts.Repeat*2, 3, opts.Seed+307)
	roughness := tcbwvClamp01(0.11 + 0.045*(1.0-filament) + 0.06*resinPocket + 0.03*(microResinNoise-0.5))

	// Analytical micro-filament slope perpendicular to the tow axis.
	filSlope := math.Cos(filPhase+towSeed*6.2831853) * 0.085 * (1.0 - resinPocket)
	var slopeX, slopeY float64
	if isWarp {
		slopeX = filSlope
	} else {
		slopeY = filSlope
	}

	return tcbwvSample{
		albedo:    col,
		height:    height,
		roughness: roughness,
		ao:        ao,
		slopeX:    slopeX,
		slopeY:    slopeY,
	}
}

// tcbwvEvalKevlar evaluates a 1x1 plain-weave ballistic/racing carbon-Kevlar hybrid.
func tcbwvEvalKevlar(u, v float64, opts tcbwvOptions) tcbwvSample {
	grid := opts.Repeat * 2
	gx := u*float64(grid) + 0.5
	gy := v*float64(grid) + 0.5

	ix := int(math.Floor(gx)) % grid
	if ix < 0 {
		ix += grid
	}
	iy := int(math.Floor(gy)) % grid
	if iy < 0 {
		iy += grid
	}
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	// Plain weave 1x1 checkerboard: warp (vertical) is jet-black carbon, weft (horizontal) is golden-amber Kevlar.
	isCarbonWarp := (ix+iy)%2 == 0

	var across, along float64
	var towID int
	if isCarbonWarp {
		across = (fx - 0.5) * 2.0
		along = fy
		towID = ix
	} else {
		across = (fy - 0.5) * 2.0
		along = fx
		towID = iy
	}

	absAcross := math.Abs(across)
	towWidth := 0.89
	crossProfile := 0.0
	if absAcross < towWidth {
		t := absAcross / towWidth
		crossProfile = math.Pow(1.0-t*t, 0.58)
	}

	// Plain weave has a tighter 1-cell over-under arch.
	spanArch := math.Sin(along * math.Pi)
	spanArch = math.Pow(math.Max(0.0, spanArch), 0.65)

	towHeight := crossProfile * (0.22 + 0.78*spanArch)
	resinPocket := 1.0 - tcbwvSmoothstep(0.05, 0.32, towHeight)

	towSeed := tcbwvHashFloat(towID, 7, opts.Seed+409)
	filFreq := 10.0
	filPhase := (across*0.5 + 0.5) * filFreq * 2.0 * math.Pi
	filFine := 0.5 + 0.5*math.Sin(filPhase+towSeed*6.2831853)
	filNoise := tcbwvPeriodicValueNoise(u, v, grid*4, grid*4, opts.Seed+503)
	filament := 0.68*filFine + 0.32*filNoise

	towJitter := (towSeed - 0.5) * 0.04
	aniso := math.Pow(spanArch, 1.15) * (0.38 + 0.62*filament)

	var towCol tcbwvRGB
	var baseRough float64
	if isCarbonWarp {
		// Jet-black carbon tow with cool graphite specular sheen.
		dark := tcbwvRGB{0.032, 0.035, 0.040}
		bright := tcbwvRGB{0.185, 0.195, 0.215}
		towCol = tcbwvLerpRGB(dark, bright, tcbwvClamp01(aniso+towJitter))
		baseRough = 0.14
	} else {
		// Golden-amber Kevlar aramid strand with warm silky fiber highlight.
		dark := tcbwvRGB{0.46, 0.31, 0.06}
		bright := tcbwvRGB{0.86, 0.66, 0.17}
		towCol = tcbwvLerpRGB(dark, bright, tcbwvClamp01(0.18+0.82*aniso+towJitter))
		baseRough = 0.23
	}

	resinCol := tcbwvRGB{0.022, 0.020, 0.018}
	col := tcbwvLerpRGB(towCol, resinCol, resinPocket)

	height := tcbwvClamp01(0.06 + 0.86*towHeight + 0.055*(filament-0.5)*(1.0-resinPocket))
	crossoverCrevice := 1.0 - spanArch
	ao := tcbwvClamp01(1.0 - 0.66*resinPocket - 0.26*crossoverCrevice*(1.0-resinPocket) - 0.05*(1.0-filament))

	microNoise := tcbwvPeriodicFBM(u, v, opts.Repeat*2, 3, opts.Seed+607)
	roughness := tcbwvClamp01(baseRough + 0.055*(1.0-filament) + 0.07*resinPocket + 0.03*(microNoise-0.5))

	filSlope := math.Cos(filPhase+towSeed*6.2831853) * 0.095 * (1.0 - resinPocket)
	var slopeX, slopeY float64
	if isCarbonWarp {
		slopeX = filSlope
	} else {
		slopeY = filSlope
	}

	return tcbwvSample{
		albedo:    col,
		height:    height,
		roughness: roughness,
		ao:        ao,
		slopeX:    slopeX,
		slopeY:    slopeY,
	}
}

// tcbwvEvalForged evaluates a marbled chopped-tow forged carbon composite using a periodic flake grid.
func tcbwvEvalForged(u, v float64, opts tcbwvOptions) tcbwvSample {
	// Spatial periodic grid: 2 flakes per cell, queried across 3x3 toroidal neighbors for O(1) exact periodicity.
	grid := opts.Repeat * 2
	if grid < 4 {
		grid = 4
	}
	gx := u * float64(grid)
	gy := v * float64(grid)
	cx := int(math.Floor(gx)) % grid
	if cx < 0 {
		cx += grid
	}
	cy := int(math.Floor(gy)) % grid
	if cy < 0 {
		cy += grid
	}

	bestElev := -1.0
	secondElev := -1.0
	var bestFlake tcbwvFlake
	bestLocalY := 0.0
	bestEdgeDist := 0.0
	found := false

	for dy := -1; dy <= 1; dy++ {
		ny := (cy + dy + grid) % grid
		for dx := -1; dx <= 1; dx++ {
			nx := (cx + dx + grid) % grid
			for layer := 0; layer < 2; layer++ {
				fl := tcbwvCellFlake(nx, ny, layer, grid, opts.Seed)
				du := tcbwvWrapDelta(u - fl.cx)
				dv := tcbwvWrapDelta(v - fl.cy)

				// Rotate into flake's local tow frame.
				lx := du*fl.cosA + dv*fl.sinA
				ly := -du*fl.sinA + dv*fl.cosA

				// Faceted chopped-tow polygon distance (clipped rectangle with slight beveled corners).
				rx := math.Abs(lx) / fl.halfLen
				ry := math.Abs(ly) / fl.halfWid
				chamfer := (rx + ry) * 0.64
				d := math.Max(math.Max(rx, ry), chamfer)
				if d <= 1.0 {
					edgeDist := 1.0 - d
					// Slight elevation bonus in flake interior so overlapping edges step cleanly.
					effElev := fl.elev + 0.08*tcbwvSmoothstep(0.0, 0.25, edgeDist)
					if effElev > bestElev {
						secondElev = bestElev
						bestElev = effElev
						bestFlake = fl
						bestLocalY = ly
						bestEdgeDist = edgeDist
						found = true
					} else if effElev > secondElev {
						secondElev = effElev
					}
				}
			}
		}
	}

	resinNoise := tcbwvPeriodicFBM(u, v, grid, 3, opts.Seed+809)
	if !found {
		// Dark glossy epoxy matrix visible between sparse chopped tows.
		base := 0.025 + 0.02*resinNoise
		return tcbwvSample{
			albedo:    tcbwvRGB{base, base * 1.04, base * 1.12},
			height:    0.14 + 0.06*resinNoise,
			roughness: 0.13 + 0.04*resinNoise,
			ao:        0.58 + 0.12*resinNoise,
		}
	}

	// Internal chopped-tow parallel carbon filaments aligned with flake orientation.
	filArg := (bestLocalY/bestFlake.halfWid)*bestFlake.freq*math.Pi + bestFlake.phase
	filStripe := 0.5 + 0.5*math.Sin(filArg)
	filFine := 0.5 + 0.5*math.Sin(filArg*2.3+bestFlake.phase*0.7)
	filGrain := 0.65*filStripe + 0.35*filFine

	// Edge bevel and resin-seam blend around each flake perimeter.
	bevel := tcbwvSmoothstep(0.0, 0.20, bestEdgeDist)
	seamMask := 1.0 - tcbwvSmoothstep(0.0, 0.10, bestEdgeDist)

	// Metallic-charcoal anisotropic glint + subtle cool/warm iridescence per orientation.
	lum := 0.045 + 0.25*bestFlake.glint*(0.55+0.45*filGrain) + 0.04*bestFlake.tone
	iridShift := (bestFlake.irid - 0.5) * 0.032 * bestFlake.glint
	flakeCol := tcbwvRGB{
		r: lum - iridShift*0.45,
		g: lum + iridShift*0.10,
		b: lum + iridShift*0.95 + 0.012*bestFlake.glint,
	}
	resinEdgeCol := tcbwvRGB{0.022, 0.024, 0.028}
	col := tcbwvLerpRGB(flakeCol, resinEdgeCol, seamMask*0.75)

	// Height reflects flake elevation layer, beveled edge, and subtle internal filament micro-relief.
	height := tcbwvClamp01(0.22 + 0.56*bestFlake.elev + 0.16*bevel + 0.045*(filGrain-0.5)*bevel)

	// AO darkens along overlapping flake steps and resin seams.
	overlapStep := 0.0
	if secondElev >= 0 {
		overlapStep = tcbwvClamp01(bestElev - secondElev)
	}
	ao := tcbwvClamp01(0.96 - 0.34*seamMask - 0.14*(1.0-bevel)*overlapStep - 0.06*(1.0-filGrain))

	// Glossy clearcoat epoxy sheen; slightly rougher on matte-angled flakes and micro-resin seams.
	roughness := tcbwvClamp01(0.10 + 0.08*(1.0-bestFlake.glint) + 0.05*seamMask + 0.03*(resinNoise-0.5))

	// Filament slope perpendicular to flake direction (along local Y).
	filDeriv := math.Cos(filArg) * 0.075 * bevel
	slopeX := -bestFlake.sinA * filDeriv
	slopeY := bestFlake.cosA * filDeriv

	return tcbwvSample{
		albedo:    col,
		height:    height,
		roughness: roughness,
		ao:        ao,
		slopeX:    slopeX,
		slopeY:    slopeY,
	}
}

func tcbwvCellFlake(cx, cy, layer, grid int, seed int64) tcbwvFlake {
	baseSeed := seed + int64(layer)*7919
	cellSize := 1.0 / float64(grid)

	ox := tcbwvHashFloat(cx, cy, baseSeed+11)
	oy := tcbwvHashFloat(cx, cy, baseSeed+23)
	angle := tcbwvHashFloat(cx, cy, baseSeed+37) * math.Pi
	sizeScale := 0.85 + 0.65*tcbwvHashFloat(cx, cy, baseSeed+53)
	aspect := 2.1 + 1.5*tcbwvHashFloat(cx, cy, baseSeed+71)
	elev := tcbwvHashFloat(cx, cy, baseSeed+89)
	tone := tcbwvHashFloat(cx, cy, baseSeed+107)
	phase := tcbwvHashFloat(cx, cy, baseSeed+131) * 6.2831853
	freq := 5.0 + 5.0*tcbwvHashFloat(cx, cy, baseSeed+151)

	// Fixed directional studio light angle for consistent forged-carbon faceted glint.
	lightAngle := 0.58
	glint := math.Pow(math.Abs(math.Cos(angle-lightAngle)), 1.85)
	irid := 0.5 + 0.5*math.Sin(2.0*angle+0.4)

	halfLen := cellSize * 0.88 * sizeScale
	halfWid := halfLen / aspect

	return tcbwvFlake{
		cx:      (float64(cx) + ox) * cellSize,
		cy:      (float64(cy) + oy) * cellSize,
		cosA:    math.Cos(angle),
		sinA:    math.Sin(angle),
		angle:   angle,
		halfLen: halfLen,
		halfWid: halfWid,
		elev:    elev,
		glint:   glint,
		irid:    irid,
		tone:    tone,
		phase:   phase,
		freq:    freq,
	}
}

func tcbwvApplyTint(col, tint tcbwvRGB, style tcbwvStyle) tcbwvRGB {
	lum := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
	strength := 0.48
	if style == tcbwvStyleKevlar {
		strength = 0.32
	}
	// Preserve dark carbon depth while tinting specular highlights and midtones.
	tinted := tcbwvRGB{
		r: col.r*(1.0-strength) + tint.r*(0.22+1.25*lum)*strength,
		g: col.g*(1.0-strength) + tint.g*(0.22+1.25*lum)*strength,
		b: col.b*(1.0-strength) + tint.b*(0.22+1.25*lum)*strength,
	}
	return tinted
}

func tcbwvApplyWear(s tcbwvSample, u, v float64, opts tcbwvOptions) tcbwvSample {
	w := opts.Wear
	hazeNoise := tcbwvPeriodicFBM(u, v, opts.Repeat*2, 3, opts.Seed+1201)
	scuff := tcbwvSmoothstep(0.42, 0.82, hazeNoise) * w

	scratch := tcbwvPeriodicScratches(u, v, opts.Repeat, opts.Seed+1409) * w

	// Clearcoat scuffing hazes the resin (higher roughness, slight pale micro-scuff lift).
	s.roughness = tcbwvClamp01(s.roughness + 0.28*scuff + 0.35*scratch)
	hazeLift := 0.06*scuff + 0.14*scratch
	s.albedo.r = tcbwvClamp01(s.albedo.r + hazeLift)
	s.albedo.g = tcbwvClamp01(s.albedo.g + hazeLift)
	s.albedo.b = tcbwvClamp01(s.albedo.b + hazeLift*1.04)

	// Micro-scratches carve shallow grooves into height and subtly darken AO.
	s.height = tcbwvClamp01(s.height - 0.07*scratch)
	s.ao = tcbwvClamp01(s.ao - 0.08*scratch - 0.04*scuff)
	return s
}

func tcbwvPeriodicScratches(u, v float64, repeat int, seed int64) float64 {
	grid := repeat
	if grid < 3 {
		grid = 3
	}
	if grid > 16 {
		grid = 16
	}
	cellSize := 1.0 / float64(grid)
	gx := u * float64(grid)
	gy := v * float64(grid)
	cx := int(math.Floor(gx)) % grid
	if cx < 0 {
		cx += grid
	}
	cy := int(math.Floor(gy)) % grid
	if cy < 0 {
		cy += grid
	}

	maxScratch := 0.0
	for dy := -1; dy <= 1; dy++ {
		ny := (cy + dy + grid) % grid
		for dx := -1; dx <= 1; dx++ {
			nx := (cx + dx + grid) % grid
			ox := (float64(nx) + tcbwvHashFloat(nx, ny, seed+3)) * cellSize
			oy := (float64(ny) + tcbwvHashFloat(nx, ny, seed+17)) * cellSize
			ang := tcbwvHashFloat(nx, ny, seed+31) * math.Pi
			halfLen := cellSize * (0.28 + 0.34*tcbwvHashFloat(nx, ny, seed+47))
			width := cellSize * 0.022

			du := tcbwvWrapDelta(u - ox)
			dv := tcbwvWrapDelta(v - oy)
			cosA, sinA := math.Cos(ang), math.Sin(ang)
			lx := du*cosA + dv*sinA
			ly := -du*sinA + dv*cosA

			if math.Abs(lx) < halfLen && math.Abs(ly) < width*2.0 {
				alongFade := 1.0 - math.Abs(lx)/halfLen
				acrossFade := 1.0 - tcbwvSmoothstep(0.0, width*2.0, math.Abs(ly))
				val := alongFade * acrossFade
				if val > maxScratch {
					maxScratch = val
				}
			}
		}
	}
	return maxScratch
}

func tcbwvPeriodicFBM(u, v float64, basePeriod, octaves int, seed int64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	sum := 0.0
	amp := 0.5
	norm := 0.0
	period := basePeriod
	for i := 0; i < octaves; i++ {
		sum += amp * tcbwvPeriodicValueNoise(u, v, period, period, seed+int64(i)*997)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tcbwvPeriodicValueNoise(u, v float64, periodX, periodY int, seed int64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	x := tcbwvWrap01(u) * float64(periodX)
	y := tcbwvWrap01(v) * float64(periodY)

	x0 := int(math.Floor(x)) % periodX
	if x0 < 0 {
		x0 += periodX
	}
	y0 := int(math.Floor(y)) % periodY
	if y0 < 0 {
		y0 += periodY
	}
	x1 := (x0 + 1) % periodX
	y1 := (y0 + 1) % periodY

	fx := tcbwvQuintic(x - math.Floor(x))
	fy := tcbwvQuintic(y - math.Floor(y))

	v00 := tcbwvHashFloat(x0, y0, seed)
	v10 := tcbwvHashFloat(x1, y0, seed)
	v01 := tcbwvHashFloat(x0, y1, seed)
	v11 := tcbwvHashFloat(x1, y1, seed)

	nx0 := v00 + (v10-v00)*fx
	nx1 := v01 + (v11-v01)*fx
	return nx0 + (nx1-nx0)*fy
}

func tcbwvHashFloat(x, y int, seed int64) float64 {
	h := uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) / float64(1<<53)
}

func tcbwvMeasureSeamlessDiff(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sumLR, sumTB float64
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		sumLR += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sumTB += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
	}
	lr := sumLR / float64(h)
	tb := sumTB / float64(w)
	if lr > tb {
		return lr
	}
	return tb
}

func tcbwvWrap01(v float64) float64 {
	v = v - math.Floor(v)
	if v >= 1.0 {
		v = 0.0
	}
	return v
}

func tcbwvWrapDelta(d float64) float64 {
	d -= math.Round(d)
	return d
}

func tcbwvQuintic(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tcbwvSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcbwvClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tcbwvLerpRGB(a, b tcbwvRGB, t float64) tcbwvRGB {
	return tcbwvRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcbwvClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcbwvToU8(v float64) uint8 {
	v = tcbwvClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tcbwvRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}

func tcbwvCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcbwvCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
