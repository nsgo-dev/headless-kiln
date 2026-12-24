package texg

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
	tgrvrDefaultStyle  = "driveway"
	tgrvrDefaultSize   = 512
	tgrvrMinSize       = 16
	tgrvrMaxSize       = 4096
	tgrvrDefaultRepeat = 8
	tgrvrMinRepeat     = 2
	tgrvrMaxRepeat     = 64
	tgrvrDefaultWear   = 0.35
	tgrvrMinWear       = 0.0
	tgrvrMaxWear       = 1.0
	tgrvrDefaultSeed   = int64(42)
)

var tgrvrStyleNames = []string{
	"driveway",
	"pea",
	"ballast",
}

var TexgravelroadCommand = &clikit.Command{
	Name:    "texgravelroad",
	Summary: "Synthesize seamless procedural crushed-limestone gravel driveway, river-pea shingle path, and railway track ballast PBR texture sets",
	Define:  tgrvrDefine,
}

type tgrvrOptions struct {
	Out    string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tgrvrOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tgrvrReport struct {
	OutPrefix        string  `json:"outPrefix"`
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
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MeanHeight       float64 `json:"meanHeight"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tgrvrResult struct {
	clikit.Result
	tgrvrReport
}

type tgrvrRGB struct {
	r, g, b float64
}

type tgrvrMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.NRGBA
	ao               *image.NRGBA
	height           *image.NRGBA
	meanLuminance    float64
	contrastStdDev   float64
	meanRoughness    float64
	meanAO           float64
	meanHeight       float64
	seamlessEdgeDiff float64
}

type tgrvrSample struct {
	albedo    tgrvrRGB
	height    float64
	roughness float64
	creviceAO float64
}

type tgrvrCellHit struct {
	d1       float64
	d2       float64
	edgeDist float64
	dx       float64
	dy       float64
	cellHash uint64
}

func tgrvrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		styleStr  string
		repeat    int
		tintHex   string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for 5-map PBR PNG set (required)")
	fs.StringVar(&styleStr, "style", tgrvrDefaultStyle, "gravel aggregate `style` ("+strings.Join(tgrvrStyleNames, ", ")+")")
	size := clikit.SizeVar(fs, tgrvrDefaultSize, tgrvrMinSize, tgrvrMaxSize)
	fs.IntVar(&repeat, "repeat", tgrvrDefaultRepeat, fmt.Sprintf("periodic primary stone cell `repeats` per tile (%d..%d)", tgrvrMinRepeat, tgrvrMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional stone aggregate `#RRGGBB` hex tint override")
	fs.Float64Var(&wear, "wear", tgrvrDefaultWear, fmt.Sprintf("tire-track dust, pebble polish, or rail-rust `wear` intensity (%g..%g)", tgrvrMinWear, tgrvrMaxWear))
	fs.Int64Var(&seed, "seed", tgrvrDefaultSeed, "deterministic integer `seed` for stone layout and mineral variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex gravelroad takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex gravelroad requires -o <prefix>")
		}

		style, err := tgrvrParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tgrvrMinRepeat || repeat > tgrvrMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tgrvrMinRepeat, tgrvrMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tgrvrMinWear || wear > tgrvrMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tgrvrMinWear, tgrvrMaxWear, wear)
		}

		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tgrvrParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tgrvrOptions{
			Out:    outPrefix,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		maps, err := tgrvrSynthesize(opts)
		if err != nil {
			return err
		}
		paths := tgrvrResolvePaths(outPrefix)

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
			if err := tgrvrWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tgrvrResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "texgravelroad"},
			tgrvrReport: tgrvrReport{
				OutPrefix:        outPrefix,
				Albedo:           paths.albedo,
				Normal:           paths.normal,
				Roughness:        paths.roughness,
				AO:               paths.ao,
				Height:           paths.height,
				Resolution:       [2]int{opts.Width, opts.Height},
				Style:            opts.Style,
				Repeat:           opts.Repeat,
				Tint:             opts.Tint,
				Wear:             opts.Wear,
				Seed:             opts.Seed,
				MeanLuminance:    maps.meanLuminance,
				ContrastStdDev:   maps.contrastStdDev,
				MeanRoughness:    maps.meanRoughness,
				MeanAO:           maps.meanAO,
				MeanHeight:       maps.meanHeight,
				SeamlessEdgeDiff: maps.seamlessEdgeDiff,
			},
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.meanLuminance, maps.meanRoughness, maps.meanAO, maps.seamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tgrvrParseStyle(s string) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(s))
	for _, valid := range tgrvrStyleNames {
		if norm == valid {
			return norm, nil
		}
	}
	return "", fmt.Errorf("expected one of %s, got %q", strings.Join(tgrvrStyleNames, ", "), s)
}

func tgrvrParseHexColor(s string) (tgrvrRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tgrvrRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tgrvrRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tgrvrRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tgrvrResolvePaths(outPrefix string) tgrvrOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tgrvrOutputPaths{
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
	return tgrvrOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tgrvrWritePNG(path string, img image.Image) error {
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

func tgrvrSynthesize(opts tgrvrOptions) (tgrvrMaps, error) {
	var tint tgrvrRGB
	hasTint := false
	if opts.Tint != "" {
		c, err := tgrvrParseHexColor(opts.Tint)
		if err != nil {
			return tgrvrMaps{}, err
		}
		tint = c
		hasTint = true
	}

	w, hgt := opts.Width, opts.Height
	rect := image.Rect(0, 0, w, hgt)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	total := w * hgt
	heightBuf := make([]float64, total)
	creviceBuf := make([]float64, total)
	lumaBuf := make([]float64, total)

	seedU := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0x517CC1B727220A95

	var sumLuma, sumRough, sumHeight float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(hgt)

	for y := 0; y < hgt; y++ {
		v := float64(y) * invH
		rowOff := y * w
		for x := 0; x < w; x++ {
			u := float64(x) * invW

			var smp tgrvrSample
			switch opts.Style {
			case "pea":
				smp = tgrvrEvalPea(u, v, opts.Repeat, opts.Wear, seedU)
			case "ballast":
				smp = tgrvrEvalBallast(u, v, opts.Repeat, opts.Wear, seedU)
			default:
				smp = tgrvrEvalDriveway(u, v, opts.Repeat, opts.Wear, seedU)
			}

			if hasTint {
				smp.albedo = tgrvrApplyTint(smp.albedo, tint, 0.55)
			}

			smp.height = tgrvrClamp01(smp.height)
			smp.roughness = tgrvrClamp01(smp.roughness)
			smp.creviceAO = tgrvrClamp01(smp.creviceAO)
			smp.albedo = tgrvrClampRGB(smp.albedo)

			idx := rowOff + x
			heightBuf[idx] = smp.height
			creviceBuf[idx] = smp.creviceAO

			luma := 0.2126*smp.albedo.r + 0.7152*smp.albedo.g + 0.0722*smp.albedo.b
			lumaBuf[idx] = luma
			sumLuma += luma
			sumRough += smp.roughness
			sumHeight += smp.height

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tgrvrByte(smp.albedo.r),
				G: tgrvrByte(smp.albedo.g),
				B: tgrvrByte(smp.albedo.b),
				A: 255,
			})
			rb := tgrvrByte(smp.roughness)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})
			hb := tgrvrByte(smp.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})
		}
	}

	// Derive periodic tangent-space normal map and periodic multi-radius cavity AO from heightBuf.
	// Each axis spans one tile, so the slope along it scales with that side.
	normalStrengthX := tgrvrNormalStrength(opts.Style, opts.Repeat, w)
	normalStrengthY := tgrvrNormalStrength(opts.Style, opts.Repeat, hgt)
	var sumAO float64

	for y := 0; y < hgt; y++ {
		ym1 := (y - 1 + hgt) % hgt
		yp1 := (y + 1) % hgt
		for x := 0; x < w; x++ {
			xm1 := (x - 1 + w) % w
			xp1 := (x + 1) % w

			// Periodic 3x3 Sobel gradient.
			hTL := heightBuf[ym1*w+xm1]
			hT := heightBuf[ym1*w+x]
			hTR := heightBuf[ym1*w+xp1]
			hL := heightBuf[y*w+xm1]
			hC := heightBuf[y*w+x]
			hR := heightBuf[y*w+xp1]
			hBL := heightBuf[yp1*w+xm1]
			hB := heightBuf[yp1*w+x]
			hBR := heightBuf[yp1*w+xp1]

			gx := (hTR + 2.0*hR + hBR) - (hTL + 2.0*hL + hBL)
			gy := (hBL + 2.0*hB + hBR) - (hTL + 2.0*hT + hTR)

			nx := -gx * normalStrengthX
			ny := -gy * normalStrengthY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tgrvrByte(nx*0.5 + 0.5),
				G: tgrvrByte(ny*0.5 + 0.5),
				B: tgrvrByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Periodic cavity occlusion over 2 wrapped radii combined with analytical crevice AO.
			occ := 0.0
			r1 := 1
			r2 := 2
			if min(w, hgt) >= 128 {
				r2 = 3
			}
			for _, rad := range []int{r1, r2} {
				xr1 := (x + rad) % w
				xl1 := (x - rad + w) % w
				yd1 := (y + rad) % hgt
				yu1 := (y - rad + hgt) % hgt
				avgRing := 0.25 * (heightBuf[y*w+xr1] + heightBuf[y*w+xl1] + heightBuf[yd1*w+x] + heightBuf[yu1*w+x])
				if diff := avgRing - hC; diff > 0 {
					occ += diff
				}
			}
			cavityAO := tgrvrClamp01(1.0 - occ*1.65)
			ao := tgrvrClamp01(creviceBuf[y*w+x] * (0.45 + 0.55*cavityAO))
			sumAO += ao
			ab := tgrvrByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ab, G: ab, B: ab, A: 255})
		}
	}

	invTotal := 1.0 / float64(total)
	meanLuma := sumLuma * invTotal
	var sumSq float64
	for _, l := range lumaBuf {
		d := l - meanLuma
		sumSq += d * d
	}

	return tgrvrMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		ao:               aoImg,
		height:           heightImg,
		meanLuminance:    meanLuma,
		contrastStdDev:   math.Sqrt(sumSq * invTotal),
		meanRoughness:    sumRough * invTotal,
		meanAO:           sumAO * invTotal,
		meanHeight:       sumHeight * invTotal,
		seamlessEdgeDiff: tgrvrSeamlessEdgeDiff(albedoImg),
	}, nil
}

func tgrvrNormalStrength(style string, repeat, size int) float64 {
	// Scale gradient strength gently with resolution so relief reads crisply at both 64 and 1024+.
	resScale := math.Sqrt(float64(size)/256.0) * (1.0 + 0.04*float64(repeat))
	switch style {
	case "pea":
		return 2.6 * resScale
	case "ballast":
		return 4.2 * resScale
	default:
		return 3.2 * resScale
	}
}

// tgrvrEvalDriveway synthesizes a compacted rural crushed-limestone gravel road:
// multi-scale angular gray/buff chips, dusty tire-track compaction bands,
// recessed inter-stone AO, and fine grit filler.
func tgrvrEvalDriveway(u, v float64, repeat int, wear float64, seed uint64) tgrvrSample {
	// Subtle periodic domain warp gives irregular crushed chip fractures.
	wx := (tgrvrFBM2D(u, v, repeat*2, repeat*2, 2, seed^0x11) - 0.5) * (0.14 / float64(repeat))
	wy := (tgrvrFBM2D(u, v, repeat*2, repeat*2, 2, seed^0x22) - 0.5) * (0.14 / float64(repeat))
	uw := tgrvrWrap01(u + wx)
	vw := tgrvrWrap01(v + wy)

	// Layer 1: Coarse angular limestone chips.
	c1 := tgrvrVoronoiPeriodic(uw, vw, repeat, repeat, 0.84, 1.32, seed^0x101)
	// Layer 2: Medium filler stone chips nestled in gaps.
	c2 := tgrvrVoronoiPeriodic(uw, vw, repeat*2, repeat*2, 0.86, 1.25, seed^0x202)
	// Layer 3: Fine compacted limestone grit.
	c3 := tgrvrVoronoiPeriodic(u, v, repeat*4, repeat*4, 0.88, 1.15, seed^0x303)

	// Per-chip height with angular tilted crushed facets.
	h1 := tgrvrAngularChipHeight(c1, 0.085, 0.24)
	h2 := tgrvrAngularChipHeight(c2, 0.075, 0.20) * 0.78
	h3 := (0.28 + 0.34*tgrvrSmoothstep(0.02, 0.16, c3.edgeDist)) * (0.75 + 0.25*tgrvrHashFloat(c3.cellHash, 1))

	// Pick dominant stone layer by height (max-composite with sharp stone contact).
	micro := tgrvrFBM2D(u, v, repeat*6, repeat*6, 3, seed^0x404)
	gritBed := 0.16 + 0.12*micro

	stoneH := h1
	activeHash := c1.cellHash
	activeEdge := c1.edgeDist
	layerKind := 1
	if h2 > stoneH {
		stoneH = h2
		activeHash = c2.cellHash
		activeEdge = c2.edgeDist
		layerKind = 2
	}
	if h3 > stoneH {
		stoneH = h3
		activeHash = c3.cellHash
		activeEdge = c3.edgeDist
		layerKind = 3
	}

	isStone := tgrvrSmoothstep(gritBed-0.04, gritBed+0.08, stoneH)
	height := tgrvrLerp(gritBed, stoneH, isStone) + (micro-0.5)*0.045

	// Periodic twin longitudinal tire-track compaction bands along U.
	trackWave := 0.5 - 0.5*math.Cos(4.0*math.Pi*u)
	trackWobble := (tgrvrFBM2D(u, v, 2, 4, 2, seed^0x505) - 0.5) * 0.22
	trackMask := tgrvrSmoothstep(0.45, 0.92, trackWave+trackWobble) * wear

	// Tire tracks compact stone relief slightly and pack pale dusty fines into crevices.
	height = height*(1.0-0.20*trackMask) + 0.12*trackMask*(1.0-isStone)

	// Crushed limestone & buff dolomite chip palette.
	pal := []tgrvrRGB{
		{0.58, 0.59, 0.57}, // cool light limestone
		{0.50, 0.51, 0.49}, // medium gray limestone
		{0.64, 0.62, 0.56}, // warm buff dolomite
		{0.55, 0.52, 0.47}, // tan-gray aggregate
		{0.44, 0.45, 0.44}, // dark blue-gray chip
		{0.68, 0.66, 0.62}, // pale chalky chip
	}
	stoneCol := tgrvrPickPalette(pal, activeHash)
	// Per-chip brightness and mineral grain variation.
	toneVar := 0.86 + 0.28*tgrvrHashFloat(activeHash, 3)
	stoneCol = tgrvrScaleRGB(stoneCol, toneVar)
	stoneCol = tgrvrMixRGB(stoneCol, tgrvrRGB{0.72, 0.71, 0.67}, 0.14*(micro-0.5))
	if layerKind == 3 {
		stoneCol = tgrvrMixRGB(stoneCol, tgrvrRGB{0.53, 0.51, 0.47}, 0.35)
	}

	// Recessed fine soil/grit filler and dusty limestone fines.
	gritCol := tgrvrMixRGB(tgrvrRGB{0.31, 0.30, 0.27}, tgrvrRGB{0.44, 0.42, 0.38}, micro)
	dustCol := tgrvrRGB{0.70, 0.68, 0.63}

	albedo := tgrvrMixRGB(gritCol, stoneCol, isStone)
	// Accumulate fine limestone dust in tire tracks and lower crevices.
	dustFill := tgrvrClamp01(trackMask*0.58 + wear*0.24*(1.0-height))
	albedo = tgrvrMixRGB(albedo, dustCol, dustFill)

	// Matte mineral roughness: crushed stone 0.78..0.92, dusty fines 0.92..0.98.
	stoneRough := 0.79 + 0.11*tgrvrHashFloat(activeHash, 5) + 0.05*(micro-0.5)
	roughness := tgrvrLerp(0.95, stoneRough, isStone)
	roughness = tgrvrLerp(roughness, 0.96, dustFill*0.65)

	// Inter-stone crevice ambient occlusion.
	crevice := tgrvrSmoothstep(0.0, 0.14, activeEdge)
	creviceAO := tgrvrLerp(0.42, 1.0, isStone*(0.55+0.45*crevice))
	creviceAO = tgrvrLerp(creviceAO, 0.78, dustFill*0.45)

	return tgrvrSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		creviceAO: creviceAO,
	}
}

// tgrvrEvalPea synthesizes rounded multicolored river pea-gravel garden & park
// footpath pebbles in warm tan, ochre, slate & quartz tones with smooth tumbled
// domes and crisp interstitial shadows.
func tgrvrEvalPea(u, v float64, repeat int, wear float64, seed uint64) tgrvrSample {
	// Primary rounded river pebbles and secondary smaller pebbles filling gaps.
	p1 := tgrvrVoronoiPeriodic(u, v, repeat, repeat, 0.80, 1.24, seed^0xA11)
	p2 := tgrvrVoronoiPeriodic(u, v, repeat*2, repeat*2, 0.82, 1.20, seed^0xB22)

	h1 := tgrvrPeaDomeHeight(p1, 0.055)
	h2 := tgrvrPeaDomeHeight(p2, 0.048) * 0.72

	sandNoise := tgrvrFBM2D(u, v, repeat*5, repeat*5, 3, seed^0xC33)
	sandBed := 0.12 + 0.08*sandNoise

	stoneH := h1
	active := p1
	if h2 > stoneH {
		stoneH = h2
		active = p2
	}

	isPebble := tgrvrSmoothstep(sandBed-0.02, sandBed+0.05, stoneH)
	// Smooth water-tumbled micro grain is much finer than crushed stone.
	pebbleGrain := tgrvrFBM2D(u, v, repeat*4, repeat*4, 2, seed^0xD44)
	height := tgrvrLerp(sandBed, stoneH, isPebble) + (pebbleGrain-0.5)*0.015

	// Multicolored river-pebble mineral palette: tan, ochre, slate, quartz, warm sienna.
	pal := []tgrvrRGB{
		{0.71, 0.60, 0.47}, // warm tan river stone
		{0.72, 0.54, 0.33}, // ochre / amber pebble
		{0.44, 0.47, 0.51}, // cool blue-slate pebble
		{0.81, 0.78, 0.72}, // milky quartz pebble
		{0.61, 0.43, 0.33}, // warm terracotta/rust pebble
		{0.57, 0.55, 0.49}, // river granite gray-taupe
		{0.76, 0.68, 0.55}, // pale sandstone buff
	}
	pebbleCol := tgrvrPickPalette(pal, active.cellHash)
	// Subtle mineral veining across individual rounded pebbles.
	vein := tgrvrFBM2D(u+0.13*tgrvrHashFloat(active.cellHash, 2), v+0.13*tgrvrHashFloat(active.cellHash, 3), repeat*3, repeat*3, 2, seed^0xE55)
	pebbleCol = tgrvrScaleRGB(pebbleCol, 0.88+0.24*tgrvrHashFloat(active.cellHash, 4))
	pebbleCol = tgrvrMixRGB(pebbleCol, tgrvrRGB{0.88, 0.86, 0.82}, 0.12*tgrvrSmoothstep(0.62, 0.85, vein))

	// Recessed sandy-loam footpath bed.
	sandCol := tgrvrMixRGB(tgrvrRGB{0.24, 0.21, 0.18}, tgrvrRGB{0.39, 0.35, 0.29}, sandNoise)
	albedo := tgrvrMixRGB(sandCol, pebbleCol, isPebble)

	// Wear darkens slightly (damp/tumbled footpath polish) and lowers roughness on pebble crowns.
	crown := tgrvrSmoothstep(0.35, 0.85, stoneH) * isPebble
	albedo = tgrvrScaleRGB(albedo, 1.0-0.12*wear*(1.0-0.4*crown))

	// Smooth tumbled pebbles have lower roughness (0.42..0.64), sandy gaps remain matte (0.90).
	basePeaRough := 0.46 + 0.18*tgrvrHashFloat(active.cellHash, 6)
	pebbleRough := tgrvrClamp01(basePeaRough - 0.14*wear*crown)
	roughness := tgrvrLerp(0.90, pebbleRough, isPebble)

	// Crisp interstitial shadow rings around each rounded pebble.
	edgeAO := tgrvrSmoothstep(0.0, 0.13, active.edgeDist)
	creviceAO := tgrvrLerp(0.28, 1.0, isPebble*(0.35+0.65*edgeAO))

	return tgrvrSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		creviceAO: creviceAO,
	}
}

// tgrvrEvalBallast synthesizes coarse angular fractured granite railway trackbed
// ballast with sharp faceted cleavage planes, deep dark void gaps, and rusty
// rail-dust patina.
func tgrvrEvalBallast(u, v float64, repeat int, wear float64, seed uint64) tgrvrSample {
	// Coarse ballast stones use slightly fewer, bolder angular cells; sub-layer wedges into voids.
	coarseCells := repeat
	if coarseCells > 3 {
		coarseCells = (repeat * 3) / 4
		if coarseCells < 2 {
			coarseCells = 2
		}
	}

	// Crisp angular domain distortion for fractured granite edges.
	wx := (tgrvrFBM2D(u, v, coarseCells*2, coarseCells*2, 2, seed^0x711) - 0.5) * (0.10 / float64(coarseCells))
	wy := (tgrvrFBM2D(u, v, coarseCells*2, coarseCells*2, 2, seed^0x722) - 0.5) * (0.10 / float64(coarseCells))
	uw := tgrvrWrap01(u + wx)
	vw := tgrvrWrap01(v + wy)

	b1 := tgrvrVoronoiPeriodic(uw, vw, coarseCells, coarseCells, 0.86, 1.38, seed^0x801)
	b2 := tgrvrVoronoiPeriodic(uw, vw, repeat*2, repeat*2, 0.88, 1.30, seed^0x802)

	h1, facet1 := tgrvrFracturedCleavageHeight(b1, 0.11)
	h2, facet2 := tgrvrFracturedCleavageHeight(b2, 0.09)
	h2 *= 0.62

	voidBed := 0.04 + 0.04*tgrvrFBM2D(u, v, repeat*4, repeat*4, 2, seed^0x803)

	stoneH := h1
	active := b1
	facetShade := facet1
	if h2 > stoneH {
		stoneH = h2
		active = b2
		facetShade = facet2
	}

	isStone := tgrvrSmoothstep(voidBed+0.02, voidBed+0.11, stoneH)
	speckle := tgrvrFBM2D(u, v, repeat*8, repeat*8, 3, seed^0x804)
	height := tgrvrLerp(voidBed, stoneH, isStone) + (speckle-0.5)*0.032*isStone

	// Fractured granite palette with feldspar/mica salt-and-pepper crystal speckle.
	pal := []tgrvrRGB{
		{0.45, 0.46, 0.48}, // medium fractured granite
		{0.37, 0.39, 0.41}, // dark basaltic granite
		{0.53, 0.53, 0.54}, // light quartz-feldspar granite
		{0.42, 0.41, 0.40}, // warm gray gneiss
		{0.32, 0.34, 0.36}, // deep charcoal granite
	}
	stoneCol := tgrvrPickPalette(pal, active.cellHash)
	stoneCol = tgrvrScaleRGB(stoneCol, (0.85+0.25*tgrvrHashFloat(active.cellHash, 2))*(0.86+0.26*facetShade))

	// Salt-and-pepper crystalline granite speckle (bright quartz flecks + dark biotite specks).
	brightFleck := tgrvrSmoothstep(0.68, 0.86, speckle)
	darkFleck := tgrvrSmoothstep(0.32, 0.14, speckle)
	stoneCol = tgrvrMixRGB(stoneCol, tgrvrRGB{0.74, 0.74, 0.73}, 0.28*brightFleck)
	stoneCol = tgrvrMixRGB(stoneCol, tgrvrRGB{0.17, 0.18, 0.19}, 0.32*darkFleck)

	// Rusty iron-oxide rail-dust patina driven by wear and low-frequency periodic streaks.
	rustNoise := tgrvrFBM2D(u, v, 3, 2, 3, seed^0x805)
	railBand := 0.55 + 0.45*math.Cos(2.0*math.Pi*u)
	rustAmount := tgrvrClamp01(wear * (0.28 + 0.65*rustNoise) * (0.55 + 0.45*railBand))
	rustCol := tgrvrMixRGB(tgrvrRGB{0.46, 0.26, 0.17}, tgrvrRGB{0.58, 0.35, 0.21}, rustNoise)
	stoneCol = tgrvrMixRGB(stoneCol, rustCol, rustAmount*0.62)

	// Deep dark void gaps between loose railway ballast chunks.
	voidCol := tgrvrMixRGB(tgrvrRGB{0.08, 0.08, 0.08}, tgrvrRGB{0.18, 0.13, 0.10}, rustAmount*0.5)
	albedo := tgrvrMixRGB(voidCol, stoneCol, isStone)

	// Rough fractured granite (0.76..0.90), rust patina & voids even rougher.
	stoneRough := 0.76 + 0.12*tgrvrHashFloat(active.cellHash, 5) + 0.08*rustAmount
	roughness := tgrvrLerp(0.96, tgrvrClamp01(stoneRough), isStone)

	// Deep dark void AO between coarse ballast chunks.
	edgeAO := tgrvrSmoothstep(0.02, 0.18, active.edgeDist)
	creviceAO := tgrvrLerp(0.14, 1.0, isStone*(0.28+0.72*edgeAO))

	return tgrvrSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		creviceAO: creviceAO,
	}
}

// tgrvrAngularChipHeight computes a beveled, tilted angular stone chip profile.
func tgrvrAngularChipHeight(hit tgrvrCellHit, gapWidth, tiltScale float64) float64 {
	bevel := tgrvrSmoothstep(gapWidth, gapWidth+0.13, hit.edgeDist)
	if bevel <= 0 {
		return 0
	}
	baseElev := 0.54 + 0.34*tgrvrHashFloat(hit.cellHash, 7)
	ang := 2.0 * math.Pi * tgrvrHashFloat(hit.cellHash, 8)
	tilt := (hit.dx*math.Cos(ang) + hit.dy*math.Sin(ang)) * tiltScale
	return tgrvrClamp01(bevel * (baseElev + tilt))
}

// tgrvrPeaDomeHeight computes a plump, water-tumbled rounded river pebble dome.
func tgrvrPeaDomeHeight(hit tgrvrCellHit, gapWidth float64) float64 {
	edgeMask := tgrvrSmoothstep(gapWidth, gapWidth+0.20, hit.edgeDist)
	if edgeMask <= 0 {
		return 0
	}
	// Smooth elliptical dome falloff from pebble center.
	rNorm := tgrvrClamp01(hit.d1 * 1.45)
	dome := math.Sqrt(tgrvrClamp01(1.0 - rNorm*rNorm))
	baseElev := 0.62 + 0.32*tgrvrHashFloat(hit.cellHash, 7)
	return tgrvrClamp01(baseElev * (0.38*edgeMask + 0.62*dome*math.Sqrt(edgeMask)))
}

// tgrvrFracturedCleavageHeight computes sharp multi-plane granite cleavage facets.
func tgrvrFracturedCleavageHeight(hit tgrvrCellHit, gapWidth float64) (float64, float64) {
	mask := tgrvrSmoothstep(gapWidth, gapWidth+0.11, hit.edgeDist)
	if mask <= 0 {
		return 0, 0
	}
	a0 := 2.0 * math.Pi * tgrvrHashFloat(hit.cellHash, 9)
	a1 := a0 + 2.09439510239 // +120 deg
	a2 := a0 + 4.18879020479 // +240 deg

	// Intersect 3 tilted cleavage planes to form crisp faceted granite ridges.
	p0 := 0.88 - 0.52*(hit.dx*math.Cos(a0)+hit.dy*math.Sin(a0))
	p1 := 0.86 - 0.56*(hit.dx*math.Cos(a1)+hit.dy*math.Sin(a1))
	p2 := 0.84 - 0.48*(hit.dx*math.Cos(a2)+hit.dy*math.Sin(a2))

	planeH := p0
	facetIdx := 0
	if p1 < planeH {
		planeH = p1
		facetIdx = 1
	}
	if p2 < planeH {
		planeH = p2
		facetIdx = 2
	}

	baseElev := 0.65 + 0.33*tgrvrHashFloat(hit.cellHash, 10)
	h := tgrvrClamp01(mask * baseElev * tgrvrClamp01(planeH))
	facetShade := 0.35 + 0.30*float64(facetIdx)
	return h, facetShade
}

// tgrvrVoronoiPeriodic evaluates a 100% periodic 2D cellular Voronoi field over [0,1)^2
// with integer cell counts (cellsX, cellsY), jitter, and per-cell anisotropic elongation.
func tgrvrVoronoiPeriodic(u, v float64, cellsX, cellsY int, jitter, anisoMax float64, seed uint64) tgrvrCellHit {
	fx := u * float64(cellsX)
	fy := v * float64(cellsY)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))

	d1 := 1e9
	d2 := 1e9
	var bestDX, bestDY float64
	var bestHash uint64

	for oy := -1; oy <= 1; oy++ {
		cy := iy + oy
		wcy := ((cy % cellsY) + cellsY) % cellsY
		for ox := -1; ox <= 1; ox++ {
			cx := ix + ox
			wcx := ((cx % cellsX) + cellsX) % cellsX

			h := tgrvrHash2D(wcx, wcy, seed)
			jx := 0.5 + (tgrvrHashFloat(h, 0)-0.5)*jitter
			jy := 0.5 + (tgrvrHashFloat(h, 1)-0.5)*jitter

			dx := (float64(cx) + jx) - fx
			dy := (float64(cy) + jy) - fy

			// Per-cell rotated anisotropic metric for natural elongated stones/pebbles.
			ang := math.Pi * tgrvrHashFloat(h, 2)
			ca := math.Cos(ang)
			sa := math.Sin(ang)
			rx := dx*ca + dy*sa
			ry := -dx*sa + dy*ca
			aspect := 1.0 + (anisoMax-1.0)*tgrvrHashFloat(h, 3)
			dist := math.Sqrt(rx*rx/(aspect*aspect) + ry*ry*aspect)

			if dist < d1 {
				d2 = d1
				d1 = dist
				bestDX = dx
				bestDY = dy
				bestHash = h
			} else if dist < d2 {
				d2 = dist
			}
		}
	}

	return tgrvrCellHit{
		d1:       d1,
		d2:       d2,
		edgeDist: d2 - d1,
		dx:       bestDX,
		dy:       bestDY,
		cellHash: bestHash,
	}
}

// tgrvrFBM2D evaluates periodic fractional Brownian motion over [0,1)^2.
func tgrvrFBM2D(u, v float64, freqX, freqY, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	px := freqX
	py := freqY
	for i := 0; i < octaves; i++ {
		sum += amp * tgrvrValueNoise2D(u, v, px, py, seed+uint64(i)*0x9E3779B97F4A7C15)
		norm += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tgrvrValueNoise2D(u, v float64, periodX, periodY int, seed uint64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	fx := u * float64(periodX)
	fy := v * float64(periodY)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)
	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	wx0 := ((x0 % periodX) + periodX) % periodX
	wx1 := (wx0 + 1) % periodX
	wy0 := ((y0 % periodY) + periodY) % periodY
	wy1 := (wy0 + 1) % periodY

	n00 := tgrvrHashFloat(tgrvrHash2D(wx0, wy0, seed), 0)
	n10 := tgrvrHashFloat(tgrvrHash2D(wx1, wy0, seed), 0)
	n01 := tgrvrHashFloat(tgrvrHash2D(wx0, wy1, seed), 0)
	n11 := tgrvrHashFloat(tgrvrHash2D(wx1, wy1, seed), 0)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tgrvrHash2D(x, y int, seed uint64) uint64 {
	h := seed ^ (uint64(uint32(x)) * 0xBF58476D1CE4E5B9) ^ (uint64(uint32(y)) * 0x94D049BB133111EB)
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return h
}

func tgrvrHashFloat(h uint64, salt uint64) float64 {
	x := h ^ (salt * 0x9E3779B97F4A7C15)
	x ^= x >> 30
	x *= 0xBF58476D1CE4E5B9
	x ^= x >> 27
	x *= 0x94D049BB133111EB
	x ^= x >> 31
	return float64(x>>11) * (1.0 / float64(uint64(1)<<53))
}

func tgrvrPickPalette(pal []tgrvrRGB, h uint64) tgrvrRGB {
	idx := int(h % uint64(len(pal)))
	return pal[idx]
}

func tgrvrApplyTint(base, tint tgrvrRGB, strength float64) tgrvrRGB {
	luma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tinted := tgrvrRGB{
		r: tint.r * (0.45 + 0.95*luma),
		g: tint.g * (0.45 + 0.95*luma),
		b: tint.b * (0.45 + 0.95*luma),
	}
	return tgrvrClampRGB(tgrvrMixRGB(base, tinted, strength))
}

func tgrvrSeamlessEdgeDiff(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		i0 := img.PixOffset(0, y)
		i1 := img.PixOffset(w-1, y)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[i0+c])-float64(img.Pix[i1+c])) / 255.0
			count++
		}
	}
	for x := 0; x < w; x++ {
		i0 := img.PixOffset(x, 0)
		i1 := img.PixOffset(x, h-1)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[i0+c])-float64(img.Pix[i1+c])) / 255.0
			count++
		}
	}
	return sum / float64(count)
}

func tgrvrWrap01(v float64) float64 {
	return v - math.Floor(v)
}

func tgrvrClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tgrvrClampRGB(c tgrvrRGB) tgrvrRGB {
	return tgrvrRGB{
		r: tgrvrClamp01(c.r),
		g: tgrvrClamp01(c.g),
		b: tgrvrClamp01(c.b),
	}
}

func tgrvrLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tgrvrMixRGB(a, b tgrvrRGB, t float64) tgrvrRGB {
	return tgrvrRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tgrvrScaleRGB(c tgrvrRGB, s float64) tgrvrRGB {
	return tgrvrRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tgrvrSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tgrvrClamp01((x - e0) / (e1 - e0))
	return t * t * (3.0 - 2.0*t)
}

func tgrvrByte(v float64) uint8 {
	return uint8(math.Round(tgrvrClamp01(v) * 255.0))
}
