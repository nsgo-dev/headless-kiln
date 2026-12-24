package texsl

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
	tsltcDefaultSize   = 512
	tsltcMinSize       = 16
	tsltcMaxSize       = 4096
	tsltcDefaultRepeat = 4
	tsltcMinRepeat     = 1
	tsltcMaxRepeat     = 16
	tsltcDefaultStyle  = "slate"
	tsltcDefaultTint   = "bluegrey"
	tsltcDefaultWear   = 0.35
	tsltcDefaultSeed   = int64(42)
)

var tsltcStyles = []string{"slate", "canyon", "shale"}
var tsltcTints = []string{"bluegrey", "ochre", "charcoal", "moss", "iron"}

var TexslatecliffCommand = &clikit.Command{
	Name:    "texslatecliff",
	Summary: "Synthesize seamless procedural stratified slate cliff, sedimentary red-ochre canyon rock layers, and coastal wet-sheen sea-cliff shale PBR textures",
	Define:  tsltcDefine,
}

type tsltcRGB struct {
	r, g, b float64
}

type tsltcPalette struct {
	base    tsltcRGB
	dark    tsltcRGB
	strataA tsltcRGB
	strataB tsltcRGB
	accent  tsltcRGB
	weather tsltcRGB
}

type tsltcOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tsltcOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tsltcResult struct {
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

type tsltcMaps struct {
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

type tsltcSample struct {
	albedo    tsltcRGB
	height    float64
	roughness float64
	cavity    float64
}

func tsltcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", tsltcDefaultStyle, "cliff rockface `style` ("+strings.Join(tsltcStyles, ", ")+")")
	size := clikit.SizeVar(fs, tsltcDefaultSize, tsltcMinSize, tsltcMaxSize)
	fs.IntVar(&repeat, "repeat", tsltcDefaultRepeat, fmt.Sprintf("strata pattern `repeats` per edge (%d..%d)", tsltcMinRepeat, tsltcMaxRepeat))
	fs.StringVar(&tint, "tint", tsltcDefaultTint, "mineral rockface `tint` ("+strings.Join(tsltcTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tsltcDefaultWear, "erosion, crevice debris, and weathering `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", tsltcDefaultSeed, "deterministic integer `seed` for geological variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex slatecliff takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex slatecliff requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tsltcIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tsltcStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tsltcIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tsltcTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tsltcMinRepeat || repeat > tsltcMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tsltcMinRepeat, tsltcMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tsltcOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tsltcSynthesize(opts)
		paths := tsltcResolvePaths(outPrefix)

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
			if err := tsltcWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tsltcResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texslatecliff"},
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

func tsltcIsValidStyle(s string) bool {
	for _, v := range tsltcStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tsltcIsValidTint(t string) bool {
	for _, v := range tsltcTints {
		if t == v {
			return true
		}
	}
	return false
}

func tsltcLookupPalette(tint string) tsltcPalette {
	switch tint {
	case "ochre":
		return tsltcPalette{
			base:    tsltcRGB{0.58, 0.30, 0.19},
			dark:    tsltcRGB{0.22, 0.11, 0.08},
			strataA: tsltcRGB{0.72, 0.45, 0.28},
			strataB: tsltcRGB{0.44, 0.19, 0.13},
			accent:  tsltcRGB{0.79, 0.62, 0.44},
			weather: tsltcRGB{0.66, 0.54, 0.41},
		}
	case "charcoal":
		return tsltcPalette{
			base:    tsltcRGB{0.21, 0.23, 0.25},
			dark:    tsltcRGB{0.07, 0.08, 0.095},
			strataA: tsltcRGB{0.31, 0.34, 0.37},
			strataB: tsltcRGB{0.14, 0.16, 0.18},
			accent:  tsltcRGB{0.50, 0.53, 0.55},
			weather: tsltcRGB{0.24, 0.31, 0.24},
		}
	case "moss":
		return tsltcPalette{
			base:    tsltcRGB{0.27, 0.31, 0.30},
			dark:    tsltcRGB{0.10, 0.12, 0.11},
			strataA: tsltcRGB{0.39, 0.43, 0.40},
			strataB: tsltcRGB{0.19, 0.22, 0.21},
			accent:  tsltcRGB{0.55, 0.58, 0.52},
			weather: tsltcRGB{0.25, 0.38, 0.18},
		}
	case "iron":
		return tsltcPalette{
			base:    tsltcRGB{0.36, 0.27, 0.24},
			dark:    tsltcRGB{0.14, 0.10, 0.09},
			strataA: tsltcRGB{0.50, 0.34, 0.26},
			strataB: tsltcRGB{0.24, 0.21, 0.22},
			accent:  tsltcRGB{0.62, 0.41, 0.27},
			weather: tsltcRGB{0.52, 0.26, 0.14},
		}
	default: // bluegrey
		return tsltcPalette{
			base:    tsltcRGB{0.30, 0.35, 0.41},
			dark:    tsltcRGB{0.11, 0.14, 0.18},
			strataA: tsltcRGB{0.44, 0.49, 0.56},
			strataB: tsltcRGB{0.21, 0.25, 0.31},
			accent:  tsltcRGB{0.66, 0.69, 0.72},
			weather: tsltcRGB{0.46, 0.47, 0.42},
		}
	}
}

func tsltcResolvePaths(outPrefix string) tsltcOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tsltcOutputPaths{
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
	return tsltcOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tsltcWritePNG(path string, img *image.NRGBA) error {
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

func tsltcSynthesize(opts tsltcOptions) tsltcMaps {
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

	pal := tsltcLookupPalette(opts.Tint)
	seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	var sumLuma, sumRough float64

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := tsltcEvalSurface(u, v, opts, pal, seed)

			idx := y*w + x
			heights[idx] = s.height
			cavities[idx] = s.cavity

			rC := tsltcClamp01(s.albedo.r)
			gC := tsltcClamp01(s.albedo.g)
			bC := tsltcClamp01(s.albedo.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tsltcToByte(rC),
				G: tsltcToByte(gC),
				B: tsltcToByte(bC),
				A: 255,
			})

			h8 := tsltcToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			ro := tsltcClamp01(s.roughness)
			ro8 := tsltcToByte(ro)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ro8, G: ro8, B: ro8, A: 255})

			luma := 0.2126*rC + 0.7152*gC + 0.0722*bC
			albedoLuma[idx] = luma
			sumLuma += luma
			sumRough += ro
		}
	}

	normalStrength := 4.4
	aoStrength := 1.55
	switch opts.Style {
	case "canyon":
		normalStrength = 3.9
		aoStrength = 1.45
	case "shale":
		normalStrength = 4.6
		aoStrength = 1.60
	}

	// Each axis spans one tile, so the slope and the AO reach scale with that axis's side.
	gradScaleX := max(normalStrength*(float64(w)/256.0), 1.2)
	gradScaleY := max(normalStrength*(float64(h)/256.0), 1.2)

	aoR1X, aoR1Y := tsltcMaxInt(1, w/64), tsltcMaxInt(1, h/64)
	aoR2X, aoR2Y := tsltcMaxInt(2, w/24), tsltcMaxInt(2, h/24)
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
				R: tsltcToByte(nx*0.5 + 0.5),
				G: tsltcToByte(ny*0.5 + 0.5),
				B: tsltcToByte(nz*0.5 + 0.5),
				A: 255,
			})

			occ := tsltcSampleAO(heights, w, h, x, y, hC, aoR1X, aoR1Y)*0.6 +
				tsltcSampleAO(heights, w, h, x, y, hC, aoR2X, aoR2Y)*0.4
			aoVal := tsltcClamp01(1.0 - occ*aoStrength - cavities[idx]*0.52)
			ao8 := tsltcToByte(aoVal)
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

	invTotal := 1.0 / float64(total)
	return tsltcMaps{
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

func tsltcSampleAO(heights []float64, w, h, x, y int, centerH float64, rx, ry int) float64 {
	var acc float64
	offsets := [8][2]int{
		{-rx, 0}, {rx, 0}, {0, -ry}, {0, ry},
		{-rx, -ry}, {rx, -ry}, {-rx, ry}, {rx, ry},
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

func tsltcEvalSurface(u, v float64, opts tsltcOptions, pal tsltcPalette, seed uint64) tsltcSample {
	switch opts.Style {
	case "canyon":
		return tsltcEvalCanyon(u, v, opts, pal, seed)
	case "shale":
		return tsltcEvalShale(u, v, opts, pal, seed)
	default:
		return tsltcEvalSlate(u, v, opts, pal, seed)
	}
}

// tsltcEvalSlate models sharp fractured blue-grey slate cliff strata with
// stepped metamorphic cleavage ledges, angular blocky fractures, quartz mineral
// veins, and weathered crevice scree.
func tsltcEvalSlate(u, v float64, opts tsltcOptions, pal tsltcPalette, seed uint64) tsltcSample {
	rep := opts.Repeat
	strataCount := rep * 4

	// Periodic geological fold warp along vertical strata coordinate.
	warpV := (tsltcFBM(u, v, rep, rep, 3, seed+101) - 0.5) * 0.14
	warpU := (tsltcFBM(u, v, rep, rep, 2, seed+137) - 0.5) * 0.06
	vStrat := v + warpV

	// Stepped slate bedding ledges with crisp overhanging cleavage lips.
	bandCoord := vStrat * float64(strataCount)
	bandIdx := tsltcWrapMod(int(math.Floor(bandCoord)), strataCount)
	bandF := bandCoord - math.Floor(bandCoord)
	bandRand := tsltcHash2(uint64(bandIdx+11), 37, seed+173)
	bandTone := tsltcHash2(uint64(bandIdx+53), 71, seed+199)

	// Asymmetric terrace profile: sharp dark under-ledge at bandF near 0, flat cleaved shelf across middle.
	ledgeLip := tsltcSmoothstep(0.03, 0.16, bandF)
	ledgeSlope := 0.25 + 0.75*ledgeLip - 0.18*tsltcSmoothstep(0.84, 0.98, bandF)
	beddingSeam := 1.0 - tsltcSmoothstep(0.0, 0.11, math.Min(bandF, 1.0-bandF))

	// Angular fractured slate slabs via anisotropic Voronoi cleavage blocks.
	uFrac := u + warpU
	vFrac := v + warpV*0.55
	f1A, f2A, cellRandA := tsltcVoronoi(uFrac, vFrac, rep*3, rep*5, 0.86, seed+241)
	f1B, f2B, cellRandB := tsltcVoronoi(uFrac, vFrac, rep*6, rep*10, 0.80, seed+313)

	crackA := 1.0 - tsltcSmoothstep(0.015, 0.11, f2A-f1A)
	crackB := 1.0 - tsltcSmoothstep(0.010, 0.085, f2B-f1B)
	fractureCrack := tsltcClamp01(crackA*0.85 + crackB*0.45)

	// Sharp faceted rock planes and fine horizontal metamorphic foliation.
	ridgeCleavage := tsltcRidgedFBM(u, v, rep*4, rep*8, 4, seed+401)
	foliation := tsltcFBM(u, v, rep*3, rep*16, 3, seed+467)
	microGrain := tsltcFBM(u, v, rep*10, rep*12, 3, seed+521)

	// Fine pale quartz mineral veins running across cleavage cracks.
	veinNoise := tsltcRidgedFBM(u+warpU*0.7, v+warpV*0.8, rep*2, rep*3, 3, seed+577)
	quartzVein := tsltcSmoothstep(0.84, 0.96, veinNoise) * (1.0 - fractureCrack*0.5)

	// Combine stepped strata, slab offsets, cleavage ridges, and deep cracks.
	slabHeight := 0.34 + ledgeSlope*0.24 + (bandRand-0.5)*0.12 + (cellRandA-0.5)*0.16 + (cellRandB-0.5)*0.06
	slabHeight += (ridgeCleavage-0.5)*0.14 + (foliation-0.5)*0.06
	height := tsltcClamp01(slabHeight - beddingSeam*0.20 - fractureCrack*0.26)

	// Weathering: crevice scree/dust and lichen speckles plus chipped edge highlights.
	crevice := tsltcClamp01(beddingSeam*0.75 + fractureCrack*0.85)
	weatherNoise := tsltcFBM(u, v, rep*5, rep*5, 4, seed+631)
	weatherField := crevice*0.58 + weatherNoise*0.48 + (1.0-ledgeSlope)*0.18
	weatherMask := tsltcWearMask(weatherField, opts.Wear)

	edgeChip := tsltcClamp01((tsltcSmoothstep(0.07, 0.17, bandF)*(1.0-tsltcSmoothstep(0.17, 0.30, bandF)) +
		tsltcSmoothstep(0.05, 0.14, f2A-f1A)*(1.0-tsltcSmoothstep(0.14, 0.24, f2A-f1A))) * (0.45 + 0.55*opts.Wear))

	strataCol := tsltcMixRGB(pal.strataB, pal.strataA, tsltcClamp01(bandTone*0.65+cellRandA*0.35))
	col := tsltcMixRGB(pal.base, strataCol, 0.62)
	col = tsltcMixRGB(col, pal.dark, tsltcClamp01(crevice*0.78+(1.0-ridgeCleavage)*0.14))
	col = tsltcMixRGB(col, pal.accent, tsltcClamp01(edgeChip*0.38+quartzVein*0.45))
	col = tsltcMixRGB(col, pal.weather, weatherMask*0.58)
	col = tsltcScaleRGB(col, 0.88+0.24*foliation)

	// Freshly cleaved slate faces are semi-matte; fractures and weathered debris are rougher.
	rough := 0.54 + crevice*0.26 + weatherMask*0.22 - edgeChip*0.10 - quartzVein*0.14 + (1.0-ridgeCleavage)*0.08 + (microGrain-0.5)*0.06
	rough = tsltcClamp01(rough)

	cavity := tsltcClamp01(crevice*0.78 + (1.0-ledgeSlope)*0.18)
	return tsltcSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tsltcEvalCanyon models sedimentary red-ochre canyon rock layers with
// undulating sandstone strata, recessed mudstone seams, vertical erosion flutes,
// and desert dust weathering.
func tsltcEvalCanyon(u, v float64, opts tsltcOptions, pal tsltcPalette, seed uint64) tsltcSample {
	rep := opts.Repeat
	macroBands := rep * 3
	fineBands := rep * 9

	// Warm sedimentary canyon blend so canyon style always reads as layered red-ochre rock
	// while still honoring the selected -tint palette.
	canyonOchre := tsltcLookupPalette("ochre")
	effPal := tsltcPalette{
		base:    tsltcMixRGB(pal.base, canyonOchre.base, 0.55),
		dark:    tsltcMixRGB(pal.dark, canyonOchre.dark, 0.50),
		strataA: tsltcMixRGB(pal.strataA, canyonOchre.strataA, 0.60),
		strataB: tsltcMixRGB(pal.strataB, canyonOchre.strataB, 0.60),
		accent:  tsltcMixRGB(pal.accent, canyonOchre.accent, 0.55),
		weather: tsltcMixRGB(pal.weather, canyonOchre.weather, 0.55),
	}

	// Broad periodic sedimentary folding warp.
	foldV := (tsltcFBM(u, v, rep, rep, 3, seed+701) - 0.5) * 0.16
	fineWarpV := (tsltcFBM(u, v, rep*3, rep*2, 3, seed+743) - 0.5) * 0.045
	vSed := v + foldV + fineWarpV

	// Primary thick sandstone beds + secondary siltstone laminations.
	mCoord := vSed * float64(macroBands)
	mIdx := tsltcWrapMod(int(math.Floor(mCoord)), macroBands)
	mFrac := mCoord - math.Floor(mCoord)
	mHardness := tsltcHash2(uint64(mIdx+19), 41, seed+787)
	mHue := tsltcHash2(uint64(mIdx+61), 89, seed+823)

	fCoord := vSed * float64(fineBands)
	fIdx := tsltcWrapMod(int(math.Floor(fCoord)), fineBands)
	fFrac := fCoord - math.Floor(fCoord)
	fTone := tsltcHash2(uint64(fIdx+29), 53, seed+859)

	// Harder sandstone beds protrude as rounded ledges; softer siltstone seams erode into recesses.
	bedProfile := math.Sin(mFrac * math.Pi)
	bedProtrude := (0.28 + 0.72*mHardness) * (0.35 + 0.65*math.Pow(tsltcClamp01(bedProfile), 0.55))
	bedSeam := 1.0 - tsltcSmoothstep(0.0, 0.14, math.Min(mFrac, 1.0-mFrac))
	fineSeam := 1.0 - tsltcSmoothstep(0.0, 0.18, math.Min(fFrac, 1.0-fFrac))

	// Vertical wind/water erosion flutes and sparse columnar joint cracks.
	flute := tsltcFBM(u, v, rep*10, rep*2, 4, seed+907)
	f1J, f2J, cellJ := tsltcVoronoi(u+foldV*0.25, v, rep*4, tsltcMaxInt(1, rep*2), 0.72, seed+953)
	jointCrack := 1.0 - tsltcSmoothstep(0.012, 0.075, f2J-f1J)
	sandGrain := tsltcFBM(u, v, rep*14, rep*14, 3, seed+997)

	height := 0.24 + bedProtrude*0.42 + (fTone-0.5)*0.09 + (flute-0.5)*0.12 + (cellJ-0.5)*0.06
	height -= bedSeam*0.18 + fineSeam*0.07 + jointCrack*0.22
	height = tsltcClamp01(height)

	// Sedimentary mineral banding color palette.
	bandCol := tsltcMixRGB(effPal.strataB, effPal.strataA, tsltcClamp01(mHue*0.70+fTone*0.30))
	if mHue > 0.72 {
		bandCol = tsltcMixRGB(bandCol, effPal.accent, (mHue-0.72)*2.2)
	}
	col := tsltcMixRGB(effPal.base, bandCol, 0.76)

	// Desert varnish darkens vertical erosion channels; seams darken with shadow.
	crevice := tsltcClamp01(bedSeam*0.72 + fineSeam*0.32 + jointCrack*0.85)
	varnish := tsltcSmoothstep(0.55, 0.85, flute) * (0.25 + 0.35*opts.Wear)
	col = tsltcMixRGB(col, effPal.dark, tsltcClamp01(crevice*0.72+varnish*0.35))

	// Windblown desert dust/sand settles on upper ledges and weathered crevices.
	dustNoise := tsltcFBM(u, v, rep*6, rep*6, 3, seed+1049)
	upperShelf := tsltcSmoothstep(0.55, 0.90, mFrac)
	dustField := upperShelf*0.48 + crevice*0.35 + dustNoise*0.45
	dustMask := tsltcWearMask(dustField, opts.Wear)
	col = tsltcMixRGB(col, effPal.weather, dustMask*0.62)
	col = tsltcScaleRGB(col, 0.90+0.20*sandGrain)

	// Matte porous sandstone roughness, roughest in dusty crevices and softer siltstone beds.
	rough := 0.72 + (1.0-mHardness)*0.10 + crevice*0.14 + dustMask*0.14 - varnish*0.10 + (sandGrain-0.5)*0.06
	rough = tsltcClamp01(rough)

	cavity := tsltcClamp01(crevice*0.72 + (1.0-bedProtrude)*0.22)
	return tsltcSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tsltcEvalShale models coastal wet-sheen sea-cliff shale with thin fissile
// laminations, flaky brittle spalling, tidal moisture runoff streaks, and
// glossy wet dark rock surfaces.
func tsltcEvalShale(u, v float64, opts tsltcOptions, pal tsltcPalette, seed uint64) tsltcSample {
	rep := opts.Repeat
	lamCount := rep * 10

	// Coastal shale leans slightly darker/cooler while preserving tint character.
	coastalPal := tsltcLookupPalette("charcoal")
	effPal := tsltcPalette{
		base:    tsltcMixRGB(pal.base, coastalPal.base, 0.35),
		dark:    tsltcMixRGB(pal.dark, coastalPal.dark, 0.40),
		strataA: tsltcMixRGB(pal.strataA, coastalPal.strataA, 0.30),
		strataB: tsltcMixRGB(pal.strataB, coastalPal.strataB, 0.35),
		accent:  pal.accent,
		weather: tsltcMixRGB(pal.weather, tsltcRGB{0.20, 0.34, 0.22}, 0.45),
	}

	// Subtle coastal tectonic undulation.
	warpV := (tsltcFBM(u, v, rep*2, rep, 3, seed+1103) - 0.5) * 0.09
	vLam := v + warpV

	// Thin fissile horizontal shale sheets.
	lamCoord := vLam * float64(lamCount)
	lamIdx := tsltcWrapMod(int(math.Floor(lamCoord)), lamCount)
	lamFrac := lamCoord - math.Floor(lamCoord)
	lamRand := tsltcHash2(uint64(lamIdx+31), 67, seed+1151)

	flakeStep := tsltcSmoothstep(0.06, 0.22, lamFrac) * (1.0 - 0.22*tsltcSmoothstep(0.80, 0.96, lamFrac))
	lamSeam := 1.0 - tsltcSmoothstep(0.0, 0.14, math.Min(lamFrac, 1.0-lamFrac))

	// Brittle blocky fracture plates & flaky spalling pockets.
	f1, f2, cellRand := tsltcVoronoi(u, v+warpV*0.4, rep*5, rep*7, 0.85, seed+1201)
	fracture := 1.0 - tsltcSmoothstep(0.012, 0.095, f2-f1)
	spallRidge := tsltcRidgedFBM(u, v, rep*6, rep*12, 4, seed+1249)
	microFlake := tsltcFBM(u, v, rep*12, rep*16, 3, seed+1297)

	height := 0.30 + flakeStep*0.24 + (lamRand-0.5)*0.10 + (cellRand-0.5)*0.16 + (spallRidge-0.5)*0.16
	height -= lamSeam*0.16 + fracture*0.24
	height = tsltcClamp01(height)

	// Tidal moisture & vertical sea-spray runoff streaks create strong wet-sheen zones.
	runoff := tsltcFBM(u, v, rep*4, rep*2, 4, seed+1361)
	seepage := tsltcFBM(u, v, rep*2, rep*2, 3, seed+1409)
	crevice := tsltcClamp01(lamSeam*0.65 + fracture*0.85)
	wetField := runoff*0.58 + seepage*0.32 + crevice*0.28
	wetMask := tsltcSmoothstep(0.36, 0.68, wetField)

	// Weathering adds salt-crust on dry upper flake edges and dark coastal algae/biofilm in wet seams.
	weatherNoise := tsltcFBM(u, v, rep*6, rep*6, 3, seed+1453)
	algaeMask := tsltcWearMask(wetMask*0.55+crevice*0.45+weatherNoise*0.30, opts.Wear)
	saltMask := tsltcWearMask((1.0-wetMask)*0.60+flakeStep*0.35+weatherNoise*0.35, opts.Wear) * 0.45

	col := tsltcMixRGB(effPal.strataB, effPal.strataA, tsltcClamp01(lamRand*0.55+cellRand*0.45))
	col = tsltcMixRGB(effPal.base, col, 0.65)
	col = tsltcMixRGB(col, effPal.dark, tsltcClamp01(crevice*0.75))
	col = tsltcMixRGB(col, effPal.weather, algaeMask*0.52)
	col = tsltcMixRGB(col, effPal.accent, saltMask*0.42)

	// Physically grounded wet rock darkening (internal scattering lowers diffuse albedo).
	wetDarken := tsltcLerp(1.0, 0.60, wetMask)
	col = tsltcScaleRGB(col, wetDarken*(0.90+0.20*microFlake))

	// Dry flaky shale is matte (~0.66), while wet coastal sheen drops roughness sharply (~0.20..0.34).
	dryRough := 0.64 + crevice*0.18 + saltMask*0.20 + (microFlake-0.5)*0.08
	wetRough := 0.20 + crevice*0.12 + algaeMask*0.14 + (1.0-spallRidge)*0.08
	rough := tsltcClamp01(tsltcLerp(dryRough, wetRough, wetMask))

	cavity := tsltcClamp01(crevice*0.75 + (1.0-flakeStep)*0.18)
	return tsltcSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

func tsltcWearMask(field, wear float64) float64 {
	if wear <= 0.001 {
		return 0
	}
	threshold := tsltcLerp(0.95, 0.25, wear)
	return tsltcSmoothstep(threshold-0.14, threshold+0.14, field) * tsltcClamp01(0.35+0.65*wear)
}

func tsltcVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2, cellRand float64) {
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
			cx := tsltcWrapMod(ix+dx, px)
			cy := tsltcWrapMod(iy+dy, py)
			jx := 0.5 + (tsltcHash2(uint64(cx), uint64(cy), seed^0x1111)-0.5)*jitter
			jy := 0.5 + (tsltcHash2(uint64(cx), uint64(cy), seed^0x2222)-0.5)*jitter
			rx := float64(dx) + jx - fx
			ry := float64(dy) + jy - fy
			d := math.Hypot(rx, ry)
			if d < f1 {
				f2 = f1
				f1 = d
				cellRand = tsltcHash2(uint64(cx), uint64(cy), seed^0x3333)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellRand
}

func tsltcRidgedFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		n := tsltcPeriodicNoise(u, v, px, py, seed+uint64(i)*0x9e3779b9)
		ridge := 1.0 - math.Abs(2.0*n-1.0)
		ridge *= ridge
		sum += amp * ridge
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

func tsltcFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * tsltcPeriodicNoise(u, v, px, py, seed+uint64(i)*0x9e3779b9)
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

func tsltcPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	x := u * float64(px)
	y := v * float64(py)
	x0 := tsltcWrapMod(int(math.Floor(x)), px)
	y0 := tsltcWrapMod(int(math.Floor(y)), py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := tsltcHash2(uint64(x0), uint64(y0), seed)
	n10 := tsltcHash2(uint64(x1), uint64(y0), seed)
	n01 := tsltcHash2(uint64(x0), uint64(y1), seed)
	n11 := tsltcHash2(uint64(x1), uint64(y1), seed)

	nx0 := tsltcLerp(n00, n10, sx)
	nx1 := tsltcLerp(n01, n11, sx)
	return tsltcLerp(nx0, nx1, sy)
}

func tsltcHash2(x, y, seed uint64) float64 {
	h := x*0x9e3779b185ebca87 ^ y*0xc2b2ae3d27d4eb4f ^ seed*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tsltcWrapMod(v, n int) int {
	if n <= 0 {
		return 0
	}
	return ((v % n) + n) % n
}

func tsltcMixRGB(a, b tsltcRGB, t float64) tsltcRGB {
	t = tsltcClamp01(t)
	return tsltcRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tsltcScaleRGB(c tsltcRGB, s float64) tsltcRGB {
	return tsltcRGB{
		r: c.r * s,
		g: c.g * s,
		b: c.b * s,
	}
}

func tsltcLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tsltcClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tsltcSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tsltcClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tsltcToByte(v float64) uint8 {
	v = tsltcClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tsltcMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
