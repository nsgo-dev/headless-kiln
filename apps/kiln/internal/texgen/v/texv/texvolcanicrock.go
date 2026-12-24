package texv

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
	tvlcrDefaultSize   = 512
	tvlcrMinSize       = 16
	tvlcrMaxSize       = 4096
	tvlcrDefaultRepeat = 4
	tvlcrMinRepeat     = 1
	tvlcrMaxRepeat     = 16
	tvlcrDefaultStyle  = "basalt"
	tvlcrDefaultTint   = "charcoal"
	tvlcrDefaultWear   = 0.35
	tvlcrDefaultSeed   = int64(42)
)

var tvlcrStyles = []string{"basalt", "magma", "obsidian"}
var tvlcrTints = []string{"charcoal", "ash", "sulfur", "ember", "iron"}

var TexvolcanicrockCommand = &clikit.Command{
	Name:    "texvolcanicrock",
	Summary: "Synthesize seamless procedural volcanic basalt lava crust, glowing magma-vein caldera rock, and fractured obsidian PBR textures",
	Define:  tvlcrDefine,
}

type tvlcrRGB struct {
	r, g, b float64
}

type tvlcrPalette struct {
	base      tvlcrRGB
	dark      tvlcrRGB
	highlight tvlcrRGB
	ash       tvlcrRGB
	mineral   tvlcrRGB
	magmaCore tvlcrRGB
	magmaEdge tvlcrRGB
	glass     tvlcrRGB
}

type tvlcrOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tvlcrOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tvlcrResult struct {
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

type tvlcrMaps struct {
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

type tvlcrSample struct {
	albedo    tvlcrRGB
	height    float64
	roughness float64
	cavity    float64
}

func tvlcrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", tvlcrDefaultStyle, "volcanic rock surface `style` ("+strings.Join(tvlcrStyles, ", ")+")")
	size := clikit.SizeVar(fs, tvlcrDefaultSize, tvlcrMinSize, tvlcrMaxSize)
	fs.IntVar(&repeat, "repeat", tvlcrDefaultRepeat, fmt.Sprintf("pattern tile `repeats` per edge (%d..%d)", tvlcrMinRepeat, tvlcrMaxRepeat))
	fs.StringVar(&tint, "tint", tvlcrDefaultTint, "volcanic mineral `tint` ("+strings.Join(tvlcrTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tvlcrDefaultWear, "pyroclastic ash, mineral crusting, and weathering `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", tvlcrDefaultSeed, "deterministic integer `seed` for surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex volcanicrock takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex volcanicrock requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tvlcrIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tvlcrStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tvlcrIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tvlcrTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tvlcrMinRepeat || repeat > tvlcrMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tvlcrMinRepeat, tvlcrMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tvlcrOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tvlcrSynthesize(opts)
		paths := tvlcrResolvePaths(outPrefix)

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
			if err := tvlcrWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tvlcrResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texvolcanicrock"},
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

func tvlcrIsValidStyle(s string) bool {
	for _, v := range tvlcrStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tvlcrIsValidTint(t string) bool {
	for _, v := range tvlcrTints {
		if t == v {
			return true
		}
	}
	return false
}

func tvlcrLookupPalette(tint string) tvlcrPalette {
	switch tint {
	case "ash":
		return tvlcrPalette{
			base:      tvlcrRGB{0.24, 0.235, 0.23},
			dark:      tvlcrRGB{0.10, 0.098, 0.102},
			highlight: tvlcrRGB{0.42, 0.41, 0.39},
			ash:       tvlcrRGB{0.58, 0.56, 0.53},
			mineral:   tvlcrRGB{0.48, 0.44, 0.38},
			magmaCore: tvlcrRGB{1.00, 0.78, 0.24},
			magmaEdge: tvlcrRGB{0.84, 0.22, 0.05},
			glass:     tvlcrRGB{0.14, 0.145, 0.16},
		}
	case "sulfur":
		return tvlcrPalette{
			base:      tvlcrRGB{0.18, 0.175, 0.155},
			dark:      tvlcrRGB{0.075, 0.072, 0.068},
			highlight: tvlcrRGB{0.34, 0.33, 0.26},
			ash:       tvlcrRGB{0.44, 0.43, 0.36},
			mineral:   tvlcrRGB{0.74, 0.66, 0.18},
			magmaCore: tvlcrRGB{1.00, 0.85, 0.28},
			magmaEdge: tvlcrRGB{0.88, 0.26, 0.04},
			glass:     tvlcrRGB{0.11, 0.12, 0.11},
		}
	case "ember":
		return tvlcrPalette{
			base:      tvlcrRGB{0.21, 0.15, 0.135},
			dark:      tvlcrRGB{0.085, 0.06, 0.058},
			highlight: tvlcrRGB{0.38, 0.25, 0.20},
			ash:       tvlcrRGB{0.46, 0.38, 0.34},
			mineral:   tvlcrRGB{0.52, 0.22, 0.13},
			magmaCore: tvlcrRGB{1.00, 0.82, 0.26},
			magmaEdge: tvlcrRGB{0.92, 0.24, 0.05},
			glass:     tvlcrRGB{0.13, 0.10, 0.11},
		}
	case "iron":
		return tvlcrPalette{
			base:      tvlcrRGB{0.16, 0.175, 0.20},
			dark:      tvlcrRGB{0.065, 0.072, 0.088},
			highlight: tvlcrRGB{0.32, 0.36, 0.42},
			ash:       tvlcrRGB{0.42, 0.44, 0.47},
			mineral:   tvlcrRGB{0.34, 0.40, 0.46},
			magmaCore: tvlcrRGB{1.00, 0.72, 0.22},
			magmaEdge: tvlcrRGB{0.82, 0.19, 0.06},
			glass:     tvlcrRGB{0.09, 0.115, 0.155},
		}
	default: // charcoal
		return tvlcrPalette{
			base:      tvlcrRGB{0.15, 0.148, 0.155},
			dark:      tvlcrRGB{0.055, 0.055, 0.062},
			highlight: tvlcrRGB{0.30, 0.295, 0.31},
			ash:       tvlcrRGB{0.43, 0.41, 0.39},
			mineral:   tvlcrRGB{0.36, 0.32, 0.27},
			magmaCore: tvlcrRGB{1.00, 0.78, 0.22},
			magmaEdge: tvlcrRGB{0.86, 0.21, 0.04},
			glass:     tvlcrRGB{0.085, 0.092, 0.112},
		}
	}
}

func tvlcrResolvePaths(outPrefix string) tvlcrOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tvlcrOutputPaths{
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
	return tvlcrOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tvlcrWritePNG(path string, img *image.NRGBA) error {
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

func tvlcrSynthesize(opts tvlcrOptions) tvlcrMaps {
	nw, nh := opts.Width, opts.Height
	total := nw * nh
	rect := image.Rect(0, 0, nw, nh)

	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	heights := make([]float64, total)
	cavities := make([]float64, total)
	albedoLuma := make([]float64, total)

	pal := tvlcrLookupPalette(opts.Tint)
	seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	invW := 1.0 / float64(nw)
	invH := 1.0 / float64(nh)

	var sumLuma, sumRough float64

	for y := 0; y < nh; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < nw; x++ {
			u := (float64(x) + 0.5) * invW
			s := tvlcrEvalSurface(u, v, opts, pal, seed)

			idx := y*nw + x
			heights[idx] = s.height
			cavities[idx] = s.cavity

			rC := tvlcrClamp01(s.albedo.r)
			gC := tvlcrClamp01(s.albedo.g)
			bC := tvlcrClamp01(s.albedo.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tvlcrToByte(rC),
				G: tvlcrToByte(gC),
				B: tvlcrToByte(bC),
				A: 255,
			})

			h8 := tvlcrToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			ro := tvlcrClamp01(s.roughness)
			ro8 := tvlcrToByte(ro)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ro8, G: ro8, B: ro8, A: 255})

			luma := 0.2126*rC + 0.7152*gC + 0.0722*bC
			albedoLuma[idx] = luma
			sumLuma += luma
			sumRough += ro
		}
	}

	normalStrength := 4.2
	aoStrength := 1.45
	switch opts.Style {
	case "magma":
		normalStrength = 4.8
		aoStrength = 1.60
	case "obsidian":
		normalStrength = 4.6
		aoStrength = 1.25
	}

	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	gradScaleX := max(normalStrength*(float64(nw)/256.0), 1.2)
	gradScaleY := max(normalStrength*(float64(nh)/256.0), 1.2)

	aoR1 := tvlcrMaxInt(1, min(nw, nh)/64)
	aoR2 := tvlcrMaxInt(2, min(nw, nh)/24)
	var sumAO float64

	for y := 0; y < nh; y++ {
		ym := (y - 1 + nh) % nh
		yp := (y + 1) % nh
		for x := 0; x < nw; x++ {
			xm := (x - 1 + nw) % nw
			xp := (x + 1) % nw
			idx := y*nw + x

			hTL := heights[ym*nw+xm]
			hT := heights[ym*nw+x]
			hTR := heights[ym*nw+xp]
			hL := heights[y*nw+xm]
			hC := heights[idx]
			hR := heights[y*nw+xp]
			hBL := heights[yp*nw+xm]
			hB := heights[yp*nw+x]
			hBR := heights[yp*nw+xp]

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
				R: tvlcrToByte(nx*0.5 + 0.5),
				G: tvlcrToByte(ny*0.5 + 0.5),
				B: tvlcrToByte(nz*0.5 + 0.5),
				A: 255,
			})

			occ := tvlcrSampleAO(heights, nw, nh, x, y, hC, aoR1)*0.6 +
				tvlcrSampleAO(heights, nw, nh, x, y, hC, aoR2)*0.4
			aoVal := tvlcrClamp01(1.0 - occ*aoStrength - cavities[idx]*0.55)
			ao8 := tvlcrToByte(aoVal)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ao8, G: ao8, B: ao8, A: 255})
			sumAO += aoVal
		}
	}

	var edgeDiff float64
	for y := 0; y < nh; y++ {
		edgeDiff += math.Abs(albedoLuma[y*nw] - albedoLuma[y*nw+(nw-1)])
	}
	for x := 0; x < nw; x++ {
		edgeDiff += math.Abs(albedoLuma[x] - albedoLuma[(nh-1)*nw+x])
	}
	edgeDiff /= float64(nw + nh)

	invTotal := 1.0 / float64(total)
	return tvlcrMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		SeamlessEdgeDiff: edgeDiff,
	}
}

func tvlcrSampleAO(heights []float64, w, h, x, y int, centerH float64, r int) float64 {
	var acc float64
	offsets := [8][2]int{
		{-r, 0}, {r, 0}, {0, -r}, {0, r},
		{-r, -r}, {r, -r}, {-r, r}, {r, r},
	}
	for _, off := range offsets {
		sx := ((x+off[0])%w + w) % w
		sy := ((y+off[1])%h + h) % h
		diff := heights[sy*w+sx] - centerH
		if diff > 0 {
			acc += diff
		}
	}
	return acc / 8.0
}

func tvlcrEvalSurface(u, v float64, opts tvlcrOptions, pal tvlcrPalette, seed uint64) tvlcrSample {
	switch opts.Style {
	case "magma":
		return tvlcrEvalMagma(u, v, opts, pal, seed)
	case "obsidian":
		return tvlcrEvalObsidian(u, v, opts, pal, seed)
	default:
		return tvlcrEvalBasalt(u, v, opts, pal, seed)
	}
}

// tvlcrEvalBasalt models cooled ropy pahoehoe basalt lava crust with domain-warped
// viscous flow folds, vesicular gas-bubble micro-pits, cooling shrinkage cracks,
// and pyroclastic ash accumulation in troughs.
func tvlcrEvalBasalt(u, v float64, opts tvlcrOptions, pal tvlcrPalette, seed uint64) tvlcrSample {
	rep := opts.Repeat

	// Periodic viscous flow warp for ropy pahoehoe lava billows.
	warpX := (tvlcrFBM(u, v, rep, rep, 4, seed+101) - 0.5) * 0.24
	warpY := (tvlcrFBM(u, v, rep, rep, 4, seed+211) - 0.5) * 0.24
	wu := u + warpX
	wv := v + warpY

	// Primary ropy folds curved along flowing lobes.
	lobeArc := math.Sin(2.0*math.Pi*float64(rep)*wv + tvlcrFBM(wu, wv, rep, rep, 3, seed+307)*4.2)
	ropePhase := 2.0*math.Pi*float64(rep*3)*wu + lobeArc*1.45 + tvlcrFBM(wu, wv, rep*2, rep*2, 3, seed+409)*2.6
	ropeFold := 0.5 + 0.5*math.Sin(ropePhase)
	// Asymmetric viscous billow profile: rounded crests, pinched troughs.
	ropeProfile := math.Pow(ropeFold, 0.72)
	ropeCrest := tvlcrSmoothstep(0.62, 0.96, ropeProfile)
	ropeTrough := 1.0 - tvlcrSmoothstep(0.05, 0.34, ropeProfile)

	// Secondary cross-wrinkles and cooling ridges.
	macroRelief := tvlcrFBM(wu, wv, rep*2, rep*2, 4, seed+521)
	ridgeDetail := tvlcrRidgedFBM(wu, wv, rep*3, rep*3, 4, seed+631)

	// Cooling shrinkage cracks via periodic Voronoi edges.
	f1Crack, f2Crack, cellRand := tvlcrVoronoi(wu, wv, rep*2, rep*2, 0.85, seed+743)
	crackDist := f2Crack - f1Crack
	crackMask := 1.0 - tvlcrSmoothstep(0.015, 0.085, crackDist)

	// Vesicular gas-bubble pits scattered over basalt crust.
	f1Ves, _, vesRand := tvlcrVoronoi(u, v, rep*7, rep*7, 0.90, seed+857)
	vesRadius := 0.16 + 0.14*vesRand
	vesPit := (1.0 - tvlcrSmoothstep(0.04, vesRadius, f1Ves)) * tvlcrSmoothstep(0.28, 0.68, vesRand)

	microGrain := tvlcrFBM(u, v, rep*8, rep*8, 3, seed+971)

	height := 0.30 + ropeProfile*0.30 + (macroRelief-0.5)*0.18 + ridgeDetail*0.14 +
		(cellRand-0.5)*0.05 - crackMask*0.24 - vesPit*0.14 + (microGrain-0.5)*0.04
	height = tvlcrClamp01(height)

	// Ash and mineral dust settle in rope troughs, cooling cracks, and vesicles.
	ashNoise := tvlcrFBM(u, v, rep*3, rep*3, 4, seed+1087)
	ashField := ropeTrough*0.48 + crackMask*0.42 + vesPit*0.25 + ashNoise*0.40 - ropeCrest*0.32
	ashMask := tvlcrWearMask(ashField, opts.Wear)

	mineralNoise := tvlcrFBM(u, v, rep*4, rep*4, 3, seed+1193)
	mineralMask := tvlcrWearMask(mineralNoise*0.65+ropeTrough*0.35-0.12, opts.Wear*0.85)

	col := tvlcrMixRGB(pal.dark, pal.base, tvlcrClamp01(0.26+ropeProfile*0.48+(macroRelief-0.5)*0.24))
	col = tvlcrMixRGB(col, pal.highlight, tvlcrClamp01(ropeCrest*0.42+ridgeDetail*0.20))
	col = tvlcrMixRGB(col, pal.dark, tvlcrClamp01(crackMask*0.72+vesPit*0.45))
	col = tvlcrMixRGB(col, pal.mineral, mineralMask*0.45)
	col = tvlcrMixRGB(col, pal.ash, ashMask*0.68)

	// Glassy cooled pahoehoe crests are slightly smoother; vesicles and ash are matte.
	rough := 0.64 - ropeCrest*0.14 + ropeTrough*0.10 + crackMask*0.18 + vesPit*0.16 +
		ashMask*0.22 + (microGrain-0.5)*0.08
	rough = tvlcrClamp01(rough)

	cavity := tvlcrClamp01(crackMask*0.78 + ropeTrough*0.32 + vesPit*0.42)
	return tvlcrSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tvlcrEvalMagma models glowing cracked magma-vein caldera rock with jagged
// cooling basalt plates separated by incandescent molten fissures and slag crust.
func tvlcrEvalMagma(u, v float64, opts tvlcrOptions, pal tvlcrPalette, seed uint64) tvlcrSample {
	rep := opts.Repeat

	// Domain warp to fracture plates into jagged tectonic islands.
	warpX := (tvlcrFBM(u, v, rep, rep, 4, seed+1301) - 0.5) * 0.16
	warpY := (tvlcrFBM(u, v, rep, rep, 4, seed+1409) - 0.5) * 0.16
	wu := u + warpX
	wv := v + warpY

	// Primary tectonic magma fissures and secondary cooling fractures.
	f1A, f2A, randA := tvlcrVoronoi(wu, wv, rep, rep, 0.86, seed+1511)
	f1B, f2B, randB := tvlcrVoronoi(wu, wv, rep*2, rep*2, 0.80, seed+1621)
	edgeA := f2A - f1A
	edgeB := f2B - f1B

	// Cooling slag width modulated by wear (more wear cools/narrows molten veins).
	veinScale := tvlcrLerp(1.18, 0.72, opts.Wear)
	primaryFissure := 1.0 - tvlcrSmoothstep(0.03*veinScale, 0.24*veinScale, edgeA)
	secondaryFissure := (1.0 - tvlcrSmoothstep(0.025*veinScale, 0.16*veinScale, edgeB)) * 0.52

	fissureMask := tvlcrClamp01(math.Max(primaryFissure, secondaryFissure))

	// Molten lava heat intensity peaks in the deepest center of fissures with a smooth blackbody gradient.
	heatNoise := tvlcrFBM(wu, wv, rep*2, rep*2, 3, seed+1733)
	coreA := 1.0 - tvlcrSmoothstep(0.00, 0.19*veinScale, edgeA)
	coreB := (1.0 - tvlcrSmoothstep(0.00, 0.12*veinScale, edgeB)) * 0.36
	magmaHeat := tvlcrClamp01(math.Max(coreA, coreB) * (0.58 + 0.46*heatNoise))
	magmaCore := tvlcrSmoothstep(0.52, 0.95, magmaHeat)
	magmaGlow := tvlcrSmoothstep(0.10, 0.85, magmaHeat) * 0.85

	// Scoria basalt crust relief on solid plates.
	crustMacro := tvlcrFBM(u, v, rep*2, rep*2, 4, seed+1847)
	crustRidge := tvlcrRidgedFBM(u, v, rep*3, rep*3, 4, seed+1951)
	microGrain := tvlcrFBM(u, v, rep*6, rep*6, 3, seed+2063)

	// Plate bevel drops steeply into magma channels.
	plateBevel := tvlcrSmoothstep(0.04, 0.24, edgeA)
	plateHeight := 0.56 + (randA-0.5)*0.12 + (randB-0.5)*0.06 + (crustMacro-0.5)*0.16 +
		crustRidge*0.16 + (microGrain-0.5)*0.05
	fissureFloor := 0.10 + heatNoise*0.10
	height := tvlcrLerp(fissureFloor, plateHeight, plateBevel*(1.0-secondaryFissure*0.45))
	height = tvlcrClamp01(height)

	// Ash and oxidized slag collect on cooled crust plates when wear increases.
	ashNoise := tvlcrFBM(u, v, rep*3, rep*3, 4, seed+2179)
	ashField := (1.0-fissureMask)*0.55 + ashNoise*0.55 - magmaGlow*0.80
	ashMask := tvlcrWearMask(ashField, opts.Wear)

	// Base charred basalt crust with heat-scorched rims and glowing magma channels.
	crustCol := tvlcrMixRGB(pal.dark, pal.base, tvlcrClamp01(0.22+crustMacro*0.48+(randA-0.5)*0.20))
	crustCol = tvlcrMixRGB(crustCol, pal.highlight, tvlcrClamp01(crustRidge*0.28))
	crustCol = tvlcrMixRGB(crustCol, pal.ash, ashMask*0.56)

	// Darken immediate crust lips before transitioning into incandescent magma.
	rimScorch := tvlcrClamp01(fissureMask * (1.0 - magmaGlow))
	col := tvlcrMixRGB(crustCol, pal.dark, rimScorch*0.72)

	magmaCol := tvlcrMixRGB(pal.magmaEdge, pal.magmaCore, magmaCore)
	col = tvlcrMixRGB(col, magmaCol, magmaGlow)

	// Charred scoria crust is very rough; molten lava channels are glossy/viscous.
	crustRough := 0.78 + (1.0-crustRidge)*0.08 + ashMask*0.12 + (microGrain-0.5)*0.08
	lavaRough := 0.26 + (1.0-magmaCore)*0.14
	rough := tvlcrLerp(crustRough, lavaRough, magmaGlow)
	rough = tvlcrClamp01(rough)

	// Deep crevices around fissure walls are occluded, except where molten glow fills them.
	cavity := tvlcrClamp01(fissureMask*0.82*(1.0-magmaCore*0.55) + (1.0-plateBevel)*0.30)
	return tvlcrSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tvlcrEvalObsidian models glassy conchoidal fractured obsidian with sharp
// Voronoi cleavage planes, concentric ripple arcs radiating from impact points,
// vitreous low roughness, and optional frosted devitrification wear.
func tvlcrEvalObsidian(u, v float64, opts tvlcrOptions, pal tvlcrPalette, seed uint64) tvlcrSample {
	rep := opts.Repeat

	// Slight periodic warp so cleavage facets feel natural rather than purely polygonal.
	warpX := (tvlcrFBM(u, v, rep*2, rep*2, 3, seed+2281) - 0.5) * 0.06
	warpY := (tvlcrFBM(u, v, rep*2, rep*2, 3, seed+2393) - 0.5) * 0.06
	wu := u + warpX
	wv := v + warpY

	// Primary glass cleavage facets with vector to nearest fracture origin.
	f1, f2, rx, ry, cellRand, cellRand2 := tvlcrVoronoiVec(wu, wv, rep*2, rep*2, 0.86, seed+2503)
	edgeDist := f2 - f1

	// Secondary fine conchoidal splinters.
	f1S, f2S, randS := tvlcrVoronoi(wu, wv, rep*4, rep*4, 0.80, seed+2617)
	subEdge := f2S - f1S

	// Per-facet plane tilt to catch specular light at distinct angles.
	tiltAngle := cellRand * 2.0 * math.Pi
	planeTilt := (rx*math.Cos(tiltAngle) + ry*math.Sin(tiltAngle)) * 0.24

	// Concentric conchoidal fracture ripples radiating from each cell's impact focus.
	rippleFreq := 22.0 + cellRand2*14.0
	conchoidal := math.Sin(f1*rippleFreq + tvlcrFBM(wu, wv, rep*4, rep*4, 2, seed+2729)*1.6)
	conchoidalFade := tvlcrSmoothstep(0.05, 0.65, f1)
	rippleH := conchoidal * 0.045 * conchoidalFade

	// Razor-sharp fracture ridges along Voronoi cell boundaries.
	ridgeSharp := 1.0 - tvlcrSmoothstep(0.005, 0.065, edgeDist)
	subCrack := 1.0 - tvlcrSmoothstep(0.004, 0.045, subEdge)

	microNoise := tvlcrFBM(u, v, rep*8, rep*8, 3, seed+2837)

	height := 0.48 + (cellRand-0.5)*0.24 + planeTilt + rippleH +
		ridgeSharp*0.16 - subCrack*0.09 + (randS-0.5)*0.04 + (microNoise-0.5)*0.02
	height = tvlcrClamp01(height)

	// Frosted devitrification haze and edge chipping driven by -wear.
	frostNoise := tvlcrFBM(u, v, rep*4, rep*4, 4, seed+2953)
	frostField := ridgeSharp*0.58 + subCrack*0.42 + frostNoise*0.48
	frostMask := tvlcrWearMask(frostField, opts.Wear)

	// Deep volcanic glass albedo with cool specular sheen along conchoidal ripples and sharp ridges.
	sheen := tvlcrClamp01(0.5 + planeTilt*1.6 + conchoidal*0.22*conchoidalFade)
	col := tvlcrMixRGB(pal.dark, pal.glass, tvlcrClamp01(0.35+sheen*0.55+(cellRand-0.5)*0.18))
	col = tvlcrMixRGB(col, pal.highlight, tvlcrClamp01(ridgeSharp*0.48+math.Max(0, conchoidal)*0.10*conchoidalFade))
	col = tvlcrMixRGB(col, pal.ash, frostMask*0.54)

	// Vitreous obsidian is glossy/mirror-like on clean cleavage planes; frosted wear and chipped ridges roughen it.
	rough := 0.12 + math.Abs(conchoidal)*0.04*conchoidalFade + ridgeSharp*0.18 + subCrack*0.14 +
		frostMask*0.48 + (microNoise-0.5)*0.03
	rough = tvlcrClamp01(rough)

	cavity := tvlcrClamp01(subCrack*0.48 + (1.0-tvlcrSmoothstep(0.0, 0.12, edgeDist))*0.24)
	return tvlcrSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

func tvlcrWearMask(field, wear float64) float64 {
	if wear <= 0.001 {
		return 0
	}
	threshold := tvlcrLerp(0.95, 0.22, wear)
	return tvlcrSmoothstep(threshold-0.14, threshold+0.14, field) * tvlcrClamp01(0.35+0.65*wear)
}

func tvlcrVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2, cellRand float64) {
	f1, f2, _, _, cellRand, _ = tvlcrVoronoiVec(u, v, px, py, jitter, seed)
	return f1, f2, cellRand
}

func tvlcrVoronoiVec(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2, bestRX, bestRY, cellRand, cellRand2 float64) {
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
			jx := 0.5 + (tvlcrHash2(uint64(cx), uint64(cy), seed^0x1111)-0.5)*jitter
			jy := 0.5 + (tvlcrHash2(uint64(cx), uint64(cy), seed^0x2222)-0.5)*jitter
			rx := float64(dx) + jx - fx
			ry := float64(dy) + jy - fy
			d := math.Hypot(rx, ry)
			if d < f1 {
				f2 = f1
				f1 = d
				bestRX = rx
				bestRY = ry
				cellRand = tvlcrHash2(uint64(cx), uint64(cy), seed^0x3333)
				cellRand2 = tvlcrHash2(uint64(cx), uint64(cy), seed^0x4444)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, bestRX, bestRY, cellRand, cellRand2
}

func tvlcrRidgedFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		n := tvlcrPeriodicNoise(u, v, px, py, seed+uint64(i)*0x7f4a7c15)
		r := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * r * r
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

func tvlcrFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * tvlcrPeriodicNoise(u, v, px, py, seed+uint64(i)*0x9e3779b9)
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

func tvlcrPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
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

	n00 := tvlcrHash2(uint64(x0), uint64(y0), seed)
	n10 := tvlcrHash2(uint64(x1), uint64(y0), seed)
	n01 := tvlcrHash2(uint64(x0), uint64(y1), seed)
	n11 := tvlcrHash2(uint64(x1), uint64(y1), seed)

	nx0 := tvlcrLerp(n00, n10, sx)
	nx1 := tvlcrLerp(n01, n11, sx)
	return tvlcrLerp(nx0, nx1, sy)
}

func tvlcrHash2(x, y, seed uint64) float64 {
	h := x*0x9e3779b185ebca87 ^ y*0xc2b2ae3d27d4eb4f ^ seed*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tvlcrMixRGB(a, b tvlcrRGB, t float64) tvlcrRGB {
	t = tvlcrClamp01(t)
	return tvlcrRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tvlcrLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tvlcrClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tvlcrSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tvlcrClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tvlcrToByte(v float64) uint8 {
	v = tvlcrClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tvlcrMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
