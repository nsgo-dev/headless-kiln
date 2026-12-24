package texbr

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
	"strings"
)

const (
	tbrtiDefaultSize   = 512
	tbrtiMinSize       = 16
	tbrtiMaxSize       = 4096
	tbrtiDefaultRepeat = 4
	tbrtiMinRepeat     = 1
	tbrtiMaxRepeat     = 16
	tbrtiDefaultStyle  = "linear"
	tbrtiDefaultTint   = "raw"
	tbrtiDefaultWear   = 0.25
	tbrtiDefaultSeed   = int64(42)
)

var tbrtiStyles = []string{"linear", "heattint", "beadblast"}
var tbrtiTints = []string{"raw", "gunmetal", "anodized", "champagne", "stealth"}

var TexbrushedtitaniumCommand = &clikit.Command{
	Name:    "texbrushedtitanium",
	Summary: "Synthesize seamless procedural brushed titanium, heat-tinted exhaust alloy, and bead-blasted tactical titanium PBR textures",
	Define:  tbrtiDefine,
}

type tbrtiRGB struct {
	r, g, b float64
}

type tbrtiPalette struct {
	base      tbrtiRGB
	dark      tbrtiRGB
	highlight tbrtiRGB
	oxide     tbrtiRGB
	scratch   tbrtiRGB
}

type tbrtiOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tbrtiOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tbrtiResult struct {
	clikit.Result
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
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tbrtiMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	SeamlessEdgeDiff float64
}

type tbrtiSample struct {
	albedo    tbrtiRGB
	height    float64
	roughness float64
	cavity    float64
}

func tbrtiDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for PBR PNG maps (required)")
	fs.StringVar(&style, "style", tbrtiDefaultStyle, "brushed titanium surface `style` ("+strings.Join(tbrtiStyles, ", ")+")")
	size := clikit.SizeVar(fs, tbrtiDefaultSize, tbrtiMinSize, tbrtiMaxSize)
	fs.IntVar(&repeat, "repeat", tbrtiDefaultRepeat, fmt.Sprintf("pattern tile `repeats` per edge (%d..%d)", tbrtiMinRepeat, tbrtiMaxRepeat))
	fs.StringVar(&tint, "tint", tbrtiDefaultTint, "titanium alloy finish `tint` ("+strings.Join(tbrtiTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tbrtiDefaultWear, "surface micro-scratch, scuff, and oxide `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", tbrtiDefaultSeed, "deterministic integer `seed` for surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex brushedtitanium takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex brushedtitanium requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tbrtiIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tbrtiStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tbrtiIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tbrtiTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tbrtiMinRepeat || repeat > tbrtiMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tbrtiMinRepeat, tbrtiMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tbrtiOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tbrtiSynthesize(opts)
		paths := tbrtiResolvePaths(outPrefix)

		toWrite := []struct {
			path string
			img  *image.NRGBA
		}{
			{paths.albedo, maps.Albedo},
			{paths.normal, maps.Normal},
			{paths.roughness, maps.Roughness},
			{paths.ao, maps.AO},
			{paths.height, maps.Height},
		}
		for _, item := range toWrite {
			if err := tbrtiWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tbrtiResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texbrushedtitanium"},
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
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			MeanAO:           maps.MeanAO,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Tint, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbrtiIsValidStyle(s string) bool {
	for _, v := range tbrtiStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tbrtiIsValidTint(t string) bool {
	for _, v := range tbrtiTints {
		if t == v {
			return true
		}
	}
	return false
}

func tbrtiLookupPalette(tint string) tbrtiPalette {
	switch tint {
	case "gunmetal":
		return tbrtiPalette{
			base:      tbrtiRGB{0.32, 0.34, 0.38},
			dark:      tbrtiRGB{0.15, 0.17, 0.20},
			highlight: tbrtiRGB{0.54, 0.57, 0.62},
			oxide:     tbrtiRGB{0.24, 0.23, 0.21},
			scratch:   tbrtiRGB{0.68, 0.71, 0.76},
		}
	case "anodized":
		return tbrtiPalette{
			base:      tbrtiRGB{0.29, 0.42, 0.59},
			dark:      tbrtiRGB{0.15, 0.23, 0.37},
			highlight: tbrtiRGB{0.52, 0.66, 0.83},
			oxide:     tbrtiRGB{0.36, 0.30, 0.48},
			scratch:   tbrtiRGB{0.73, 0.77, 0.82},
		}
	case "champagne":
		return tbrtiPalette{
			base:      tbrtiRGB{0.63, 0.57, 0.47},
			dark:      tbrtiRGB{0.38, 0.33, 0.26},
			highlight: tbrtiRGB{0.82, 0.77, 0.66},
			oxide:     tbrtiRGB{0.46, 0.37, 0.26},
			scratch:   tbrtiRGB{0.86, 0.83, 0.77},
		}
	case "stealth":
		return tbrtiPalette{
			base:      tbrtiRGB{0.18, 0.19, 0.21},
			dark:      tbrtiRGB{0.09, 0.10, 0.12},
			highlight: tbrtiRGB{0.33, 0.35, 0.38},
			oxide:     tbrtiRGB{0.14, 0.14, 0.13},
			scratch:   tbrtiRGB{0.50, 0.52, 0.56},
		}
	default: // raw
		return tbrtiPalette{
			base:      tbrtiRGB{0.58, 0.59, 0.61},
			dark:      tbrtiRGB{0.35, 0.36, 0.39},
			highlight: tbrtiRGB{0.78, 0.79, 0.82},
			oxide:     tbrtiRGB{0.42, 0.40, 0.36},
			scratch:   tbrtiRGB{0.86, 0.87, 0.90},
		}
	}
}

func tbrtiResolvePaths(outPrefix string) tbrtiOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tbrtiOutputPaths{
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
	return tbrtiOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tbrtiWritePNG(path string, img *image.NRGBA) error {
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

func tbrtiSynthesize(opts tbrtiOptions) tbrtiMaps {
	w, h := opts.Width, opts.Height
	total := w * h
	rect := image.Rect(0, 0, w, h)

	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	heights := make([]float64, total)
	cavities := make([]float64, total)
	albedoLuma := make([]float64, total)

	pal := tbrtiLookupPalette(opts.Tint)
	seed := uint64(opts.Seed) ^ 0x517cc1b727220a95
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	var sumLuma, sumRough float64

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := tbrtiEvalSurface(u, v, opts, pal, seed)

			idx := y*w + x
			heights[idx] = s.height
			cavities[idx] = s.cavity

			rC := tbrtiClamp01(s.albedo.r)
			gC := tbrtiClamp01(s.albedo.g)
			bC := tbrtiClamp01(s.albedo.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tbrtiToByte(rC),
				G: tbrtiToByte(gC),
				B: tbrtiToByte(bC),
				A: 255,
			})

			h8 := tbrtiToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			ro := tbrtiClamp01(s.roughness)
			ro8 := tbrtiToByte(ro)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ro8, G: ro8, B: ro8, A: 255})

			luma := 0.2126*rC + 0.7152*gC + 0.0722*bC
			albedoLuma[idx] = luma
			sumLuma += luma
			sumRough += ro
		}
	}

	normalStrength := 2.4
	aoStrength := 1.15
	switch opts.Style {
	case "heattint":
		normalStrength = 3.2
		aoStrength = 1.35
	case "beadblast":
		normalStrength = 3.6
		aoStrength = 1.45
	}

	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	gradScaleX := max(normalStrength*(float64(w)/256.0), 1.0)
	gradScaleY := max(normalStrength*(float64(h)/256.0), 1.0)

	// The AO ring radii are fractions of the tile, so each axis takes its own from its side.
	aoR1X, aoR1Y := tbrtiMaxInt(1, w/64), tbrtiMaxInt(1, h/64)
	aoR2X, aoR2Y := tbrtiMaxInt(2, w/24), tbrtiMaxInt(2, h/24)
	var sumAO float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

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

			// OpenGL tangent-space convention: +X right, +Y up, +Z out.
			nx := -dx
			ny := dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tbrtiToByte(nx*0.5 + 0.5),
				G: tbrtiToByte(ny*0.5 + 0.5),
				B: tbrtiToByte(nz*0.5 + 0.5),
				A: 255,
			})

			occ := tbrtiSampleAO(heights, w, h, x, y, hC, aoR1X, aoR1Y)*0.6 +
				tbrtiSampleAO(heights, w, h, x, y, hC, aoR2X, aoR2Y)*0.4
			aoVal := tbrtiClamp01(1.0 - occ*aoStrength - cavities[idx]*0.55)
			ao8 := tbrtiToByte(aoVal)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ao8, G: ao8, B: ao8, A: 255})
			sumAO += aoVal
		}
	}

	var edgeDiff float64
	for y := 0; y < h; y++ {
		edgeDiff += math.Abs(albedoLuma[y*w] - albedoLuma[y*w+(w-1)])
	}
	for x := 0; x < w; x++ {
		edgeDiff += math.Abs(albedoLuma[x] - albedoLuma[(h-1)*w+x])
	}
	edgeDiff /= float64(w + h)

	return tbrtiMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma / float64(total),
		MeanRoughness:    sumRough / float64(total),
		MeanAO:           sumAO / float64(total),
		SeamlessEdgeDiff: edgeDiff,
	}
}

func tbrtiSampleAO(heights []float64, w, h, x, y int, hC float64, radiusX, radiusY int) float64 {
	var acc float64
	dirs := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}
	for _, d := range dirs {
		sx := ((x+d[0]*radiusX)%w + w) % w
		sy := ((y+d[1]*radiusY)%h + h) % h
		diff := heights[sy*w+sx] - hC
		if diff > 0 {
			acc += diff
		}
	}
	return acc / 8.0
}

func tbrtiEvalSurface(u, v float64, opts tbrtiOptions, pal tbrtiPalette, seed uint64) tbrtiSample {
	u = u - math.Floor(u)
	v = v - math.Floor(v)
	switch opts.Style {
	case "heattint":
		return tbrtiEvalHeatTint(u, v, opts, pal, seed)
	case "beadblast":
		return tbrtiEvalBeadBlast(u, v, opts, pal, seed)
	default:
		return tbrtiEvalLinear(u, v, opts, pal, seed)
	}
}

// tbrtiEvalLinear synthesizes fine linear anisotropic brushed titanium with
// subtle aerospace panel seams, countersunk flush fasteners, and micro-scratches.
func tbrtiEvalLinear(u, v float64, opts tbrtiOptions, pal tbrtiPalette, seed uint64) tbrtiSample {
	rep := opts.Repeat

	// Multi-scale anisotropic brushing streaks along the horizontal axis.
	coarseBrush := tbrtiFBM(u, v, rep*2, rep*16, 4, seed^0x1011)
	fineBrush := tbrtiFBM(u, v, rep*4, rep*48, 3, seed^0x2022)
	microGrain := tbrtiPeriodicNoise(u, v, rep*8, rep*64, seed^0x3033)
	sheenWave := tbrtiFBM(u, v, rep, rep*2, 3, seed^0x4044)

	brushField := coarseBrush*0.50 + fineBrush*0.35 + microGrain*0.15

	// Machined aerospace panel grid with subtle staggered seams.
	panelCols := rep
	panelRows := rep
	rowIdx := int(math.Floor(v * float64(panelRows)))
	rowOffset := 0.0
	if rowIdx%2 == 1 {
		rowOffset = 0.5
	}
	px := u*float64(panelCols) + rowOffset
	py := v * float64(panelRows)
	pCellX := ((int(math.Floor(px)) % panelCols) + panelCols) % panelCols
	pCellY := ((int(math.Floor(py)) % panelRows) + panelRows) % panelRows
	fx := px - math.Floor(px)
	fy := py - math.Floor(py)

	panelTintVar := (tbrtiHash2(uint64(pCellX), uint64(pCellY), seed^0x5055) - 0.5) * 0.08
	distEdgeX := math.Min(fx, 1.0-fx)
	distEdgeY := math.Min(fy, 1.0-fy)
	distEdge := math.Min(distEdgeX, distEdgeY)

	seamMask := 1.0 - tbrtiSmoothstep(0.008, 0.022, distEdge)
	bevelMask := tbrtiSmoothstep(0.014, 0.028, distEdge) * (1.0 - tbrtiSmoothstep(0.028, 0.055, distEdge))

	// Flush countersunk aerospace rivets near panel corners.
	fastenerDepth, fastenerRim := tbrtiEvalFlushFasteners(fx, fy)

	// Directional wear scratches and subtle handling patina (periods divisible by 4 for exact sheared periodicity).
	scratchNoise := tbrtiFBM(u+v*0.25, v-u*0.25, rep*8, rep*32, 3, seed^0x6066)
	scuffField := tbrtiFBM(u, v, rep*3, rep*3, 4, seed^0x7077)
	scratchMask := tbrtiWearMask(scratchNoise*0.75+bevelMask*0.35, opts.Wear) * 0.75
	oxideMask := tbrtiWearMask(scuffField*0.65+seamMask*0.45+fastenerRim*0.35, opts.Wear) * 0.55

	height := 0.62 +
		(brushField-0.5)*0.16 +
		(sheenWave-0.5)*0.04 +
		bevelMask*0.03 -
		seamMask*0.36 -
		fastenerDepth*0.24 -
		scratchMask*0.05
	height = tbrtiClamp01(height)

	col := tbrtiMixRGB(pal.dark, pal.base, tbrtiClamp01(0.45+brushField*0.55+panelTintVar))
	col = tbrtiMixRGB(col, pal.highlight, tbrtiClamp01((fineBrush-0.45)*0.9+bevelMask*0.35))
	col = tbrtiMixRGB(col, pal.dark, seamMask*0.72+fastenerDepth*0.45)
	col = tbrtiMixRGB(col, pal.oxide, oxideMask*0.50)
	col = tbrtiMixRGB(col, pal.scratch, scratchMask*0.70)

	rough := 0.30 +
		(1.0-brushField)*0.10 +
		(sheenWave-0.5)*0.06 +
		seamMask*0.22 +
		fastenerDepth*0.14 +
		oxideMask*0.26 -
		scratchMask*0.14 -
		bevelMask*0.05
	rough = tbrtiClamp01(rough)

	cavity := tbrtiClamp01(seamMask*0.80 + fastenerDepth*0.65 + fastenerRim*0.20)

	return tbrtiSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tbrtiEvalHeatTint synthesizes heat-tinted rainbow titanium exhaust alloy
// with TIG-weld bead seams and thin-film thermal oxide interference bands.
func tbrtiEvalHeatTint(u, v float64, opts tbrtiOptions, pal tbrtiPalette, seed uint64) tbrtiSample {
	rep := opts.Repeat

	// Anisotropic brushed metal substrate under the thermal oxide film.
	brushCoarse := tbrtiFBM(u, v, rep*2, rep*20, 4, seed^0x8111)
	brushFine := tbrtiFBM(u, v, rep*4, rep*48, 3, seed^0x8222)
	brush := brushCoarse*0.55 + brushFine*0.45

	// Organic periodic warp for the heat-affected zone around weld seams.
	warpX := (tbrtiFBM(u, v, rep*2, rep*2, 3, seed^0x8333) - 0.5) * 0.16
	warpY := (tbrtiFBM(u, v, rep*2, rep*2, 3, seed^0x8444) - 0.5) * 0.10

	// Periodic vertical weld seams (rep per tile) with TIG ripple beads.
	gu := u*float64(rep) + warpX
	fu := gu - math.Floor(gu)
	distWeld := math.Abs(fu - 0.5)

	// TIG weld dime-stack ripples along V.
	rippleFreq := float64(rep * 10)
	ripplePhase := v*rippleFreq + warpY*2.0
	rippleWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*ripplePhase)
	weldWidth := 0.055 + 0.012*rippleWave
	weldMask := 1.0 - tbrtiSmoothstep(weldWidth*0.45, weldWidth, distWeld)
	weldCrest := math.Sqrt(math.Max(0, 1.0-math.Min(1.0, distWeld/weldWidth)*math.Min(1.0, distWeld/weldWidth)))
	weldToe := tbrtiSmoothstep(weldWidth*0.80, weldWidth*1.05, distWeld) * (1.0 - tbrtiSmoothstep(weldWidth*1.05, weldWidth*1.45, distWeld))

	// Heat-affected zone distance drives thin-film interference spectrum.
	thermalNoise := tbrtiFBM(u, v, rep*2, rep*3, 4, seed^0x8555)
	heatZone := 1.0 - tbrtiSmoothstep(0.04, 0.44, distWeld+(thermalNoise-0.5)*0.12)
	// Map heatZone [0..1] into rainbow titanium oxide interference color.
	tempParam := tbrtiClamp01(heatZone*1.12 + (thermalNoise-0.5)*0.18)
	heatColor := tbrtiHeatTemperRamp(tempParam)

	// Exhaust carbon soot and wear scratches (periods divisible by 4 for exact sheared periodicity).
	sootNoise := tbrtiFBM(u, v, rep*4, rep*4, 4, seed^0x8666)
	scratchNoise := tbrtiFBM(u+v*0.25, v-u*0.25, rep*8, rep*32, 3, seed^0x8777)
	sootMask := tbrtiWearMask(sootNoise*0.65+weldToe*0.50+(1.0-heatZone)*0.25, opts.Wear) * 0.72
	scratchMask := tbrtiWearMask(scratchNoise*0.72+weldCrest*0.25, opts.Wear) * 0.55

	height := 0.52 +
		(brush-0.5)*0.12 +
		weldCrest*(0.24+0.09*rippleWave) -
		weldToe*0.14 -
		scratchMask*0.04
	height = tbrtiClamp01(height)

	// Blend base brushed titanium with thin-film rainbow temper and weld sheen.
	metalCol := tbrtiMixRGB(pal.dark, pal.base, tbrtiClamp01(0.42+brush*0.58))
	metalCol = tbrtiMixRGB(metalCol, pal.highlight, tbrtiClamp01((brushFine-0.5)*0.8))

	temperBlend := tbrtiSmoothstep(0.08, 0.85, heatZone) * 0.78
	col := tbrtiMixRGB(metalCol, heatColor, temperBlend)
	// Brighter specular oxide on the weld bead crests.
	col = tbrtiMixRGB(col, tbrtiMixRGB(pal.highlight, heatColor, 0.45), weldMask*0.42*rippleWave)
	col = tbrtiMixRGB(col, pal.dark, weldToe*0.55)
	col = tbrtiMixRGB(col, tbrtiRGB{0.08, 0.08, 0.09}, sootMask*0.75)
	col = tbrtiMixRGB(col, pal.scratch, scratchMask*0.65)

	// Tempered smooth zones are glossier; weld toe and soot are rougher.
	rough := 0.28 +
		(1.0-brush)*0.09 -
		temperBlend*0.08 +
		weldMask*0.12 +
		weldToe*0.20 +
		sootMask*0.38 -
		scratchMask*0.12
	rough = tbrtiClamp01(rough)

	cavity := tbrtiClamp01(weldToe*0.78 + sootMask*0.28)

	return tbrtiSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tbrtiEvalBeadBlast synthesizes bead-blasted matte tactical titanium plating
// with isotropic micro-peened glass-bead dimples, recessed panel channels, and
// edge-worn armor chamfers.
func tbrtiEvalBeadBlast(u, v float64, opts tbrtiOptions, pal tbrtiPalette, seed uint64) tbrtiSample {
	rep := opts.Repeat

	// High-frequency isotropic glass-bead peening dimples.
	f1, f2, cellRand := tbrtiVoronoi(u, v, rep*14, rep*14, 0.88, seed^0x9111)
	microSparkle := tbrtiFBM(u, v, rep*16, rep*16, 4, seed^0x9222)
	macroMottle := tbrtiFBM(u, v, rep*2, rep*2, 3, seed^0x9333)
	peenDimple := tbrtiClamp01(f1 * 1.45)
	peenRim := 1.0 - tbrtiSmoothstep(0.0, 0.20, f2-f1)

	// Tactical modular armor plating grid.
	px := u * float64(rep)
	py := v * float64(rep)
	cellX := ((int(math.Floor(px)) % rep) + rep) % rep
	cellY := ((int(math.Floor(py)) % rep) + rep) % rep
	fx := px - math.Floor(px)
	fy := py - math.Floor(py)

	panelVar := (tbrtiHash2(uint64(cellX), uint64(cellY), seed^0x9444) - 0.5) * 0.09

	// Recessed panel channels with 45-degree chamfered bevels.
	distEdgeX := math.Min(fx, 1.0-fx)
	distEdgeY := math.Min(fy, 1.0-fy)
	distEdge := math.Min(distEdgeX, distEdgeY)
	channelMask := 1.0 - tbrtiSmoothstep(0.015, 0.036, distEdge)
	chamferMask := tbrtiSmoothstep(0.025, 0.050, distEdge) * (1.0 - tbrtiSmoothstep(0.050, 0.090, distEdge))

	// Recessed tactical fastener sockets at panel corners.
	socketDepth, socketRim := tbrtiEvalFlushFasteners(fx, fy)

	// Tactical edge-burnish wear on chamfers and grime in channels.
	wearNoise := tbrtiFBM(u, v, rep*6, rep*6, 4, seed^0x9555)
	edgeBurnish := tbrtiWearMask(chamferMask*0.78+socketRim*0.55+wearNoise*0.32, opts.Wear) * 0.85
	grimeMask := tbrtiWearMask(channelMask*0.72+socketDepth*0.65+wearNoise*0.35, opts.Wear) * 0.72

	height := 0.66 -
		(1.0-peenDimple)*0.09 +
		peenRim*0.03 +
		(microSparkle-0.5)*0.06 +
		chamferMask*0.05 -
		channelMask*0.44 -
		socketDepth*0.30
	height = tbrtiClamp01(height)

	// Matte diffused titanium base with subtle peen sparkle.
	peenShade := 0.35 + microSparkle*0.35 + cellRand*0.18 + macroMottle*0.12 + panelVar
	col := tbrtiMixRGB(pal.dark, pal.base, tbrtiClamp01(peenShade))
	col = tbrtiMixRGB(col, pal.highlight, tbrtiClamp01(peenRim*0.18+chamferMask*0.24))
	col = tbrtiMixRGB(col, pal.dark, channelMask*0.75+socketDepth*0.62)
	col = tbrtiMixRGB(col, pal.oxide, grimeMask*0.62)
	col = tbrtiMixRGB(col, pal.scratch, edgeBurnish*0.78)

	// Bead-blasted surfaces are distinctly rougher/matte than brushed linear titanium.
	rough := 0.56 +
		(1.0-microSparkle)*0.10 +
		(1.0-peenDimple)*0.06 +
		channelMask*0.18 +
		grimeMask*0.18 -
		edgeBurnish*0.26
	rough = tbrtiClamp01(rough)

	cavity := tbrtiClamp01(channelMask*0.85 + socketDepth*0.75 + grimeMask*0.22)

	return tbrtiSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tbrtiHeatTemperRamp maps a normalized thermal oxide thickness parameter [0..1]
// through the titanium heat-tempering interference spectrum:
// silver -> pale straw -> bronze-gold -> magenta-violet -> cobalt blue -> cyan-steel.
func tbrtiHeatTemperRamp(t float64) tbrtiRGB {
	t = tbrtiClamp01(t)
	stops := []struct {
		pos float64
		col tbrtiRGB
	}{
		{0.00, tbrtiRGB{0.62, 0.63, 0.66}}, // bare silver titanium
		{0.20, tbrtiRGB{0.76, 0.66, 0.42}}, // pale straw gold
		{0.42, tbrtiRGB{0.68, 0.42, 0.28}}, // bronze amber
		{0.62, tbrtiRGB{0.52, 0.24, 0.56}}, // temper magenta-violet
		{0.82, tbrtiRGB{0.18, 0.36, 0.74}}, // electric cobalt blue
		{1.00, tbrtiRGB{0.34, 0.62, 0.72}}, // high-heat cyan steel
	}
	for i := 0; i < len(stops)-1; i++ {
		a := stops[i]
		b := stops[i+1]
		if t >= a.pos && t <= b.pos {
			local := (t - a.pos) / (b.pos - a.pos)
			return tbrtiMixRGB(a.col, b.col, local)
		}
	}
	return stops[len(stops)-1].col
}

// tbrtiEvalFlushFasteners evaluates four symmetric flush countersunk fasteners
// near the corners of a normalized [0,1) x [0,1) panel cell.
func tbrtiEvalFlushFasteners(fx, fy float64) (depth, rim float64) {
	corners := [4][2]float64{
		{0.14, 0.14},
		{0.86, 0.14},
		{0.14, 0.86},
		{0.86, 0.86},
	}
	const radius = 0.042
	for _, c := range corners {
		d := math.Hypot(fx-c[0], fy-c[1])
		if d < radius*1.7 {
			// Countersink groove ring around fastener head + central hex recess.
			ring := 1.0 - tbrtiSmoothstep(0.004, 0.014, math.Abs(d-radius))
			centerRecess := 1.0 - tbrtiSmoothstep(radius*0.25, radius*0.50, d)
			curDepth := math.Max(ring*0.85, centerRecess*0.95)
			if curDepth > depth {
				depth = curDepth
			}
			curRim := tbrtiSmoothstep(radius*0.95, radius*1.20, d) * (1.0 - tbrtiSmoothstep(radius*1.20, radius*1.65, d))
			if curRim > rim {
				rim = curRim
			}
		}
	}
	return depth, rim
}

func tbrtiWearMask(field, wear float64) float64 {
	if wear <= 0.001 {
		return 0
	}
	threshold := tbrtiLerp(0.95, 0.25, wear)
	return tbrtiSmoothstep(threshold-0.14, threshold+0.14, field) * tbrtiClamp01(0.35+0.65*wear)
}

func tbrtiVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2, cellRand float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	gx := u * float64(px)
	gy := v * float64(py)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	f1 = 1e9
	f2 = 1e9

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ((ix+dx)%px + px) % px
			cy := ((iy+dy)%py + py) % py
			jx := 0.5 + (tbrtiHash2(uint64(cx), uint64(cy), seed^0x1111)-0.5)*jitter
			jy := 0.5 + (tbrtiHash2(uint64(cx), uint64(cy), seed^0x2222)-0.5)*jitter
			rx := float64(dx) + jx - fx
			ry := float64(dy) + jy - fy
			d := math.Hypot(rx, ry)
			if d < f1 {
				f2 = f1
				f1 = d
				cellRand = tbrtiHash2(uint64(cx), uint64(cy), seed^0x3333)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellRand
}

func tbrtiFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * tbrtiPeriodicNoise(u, v, px, py, seed+uint64(i)*0x9e3779b9)
		ampSum += amp
		px *= 2
		py *= 2
		amp *= 0.5
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tbrtiPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	x := u * float64(px)
	y := v * float64(py)
	x0 := ((int(math.Floor(x)) % px) + px) % px
	y0 := ((int(math.Floor(y)) % py) + py) % py
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := tbrtiHash2(uint64(x0), uint64(y0), seed)
	n10 := tbrtiHash2(uint64(x1), uint64(y0), seed)
	n01 := tbrtiHash2(uint64(x0), uint64(y1), seed)
	n11 := tbrtiHash2(uint64(x1), uint64(y1), seed)

	nx0 := tbrtiLerp(n00, n10, sx)
	nx1 := tbrtiLerp(n01, n11, sx)
	return tbrtiLerp(nx0, nx1, sy)
}

func tbrtiHash2(x, y, seed uint64) float64 {
	h := x*0x9e3779b185ebca87 ^ y*0xc2b2ae3d27d4eb4f ^ seed*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tbrtiMixRGB(a, b tbrtiRGB, t float64) tbrtiRGB {
	t = tbrtiClamp01(t)
	return tbrtiRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tbrtiLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tbrtiClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tbrtiSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tbrtiClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tbrtiToByte(v float64) uint8 {
	v = tbrtiClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tbrtiMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
