package texmo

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
	tmsbkDefaultSize   = 512
	tmsbkMinSize       = 16
	tmsbkMaxSize       = 4096
	tmsbkDefaultRepeat = 4
	tmsbkMinRepeat     = 1
	tmsbkMaxRepeat     = 16
	tmsbkDefaultStyle  = "oak"
	tmsbkDefaultTint   = "forest"
	tmsbkDefaultWear   = 0.40
	tmsbkDefaultSeed   = int64(42)
)

var tmsbkStyles = []string{"oak", "birch", "pine"}
var tmsbkTints = []string{"forest", "emerald", "autumn", "lichen", "charred"}

var TexmossybarkCommand = &clikit.Command{
	Name:    "texmossybark",
	Summary: "Synthesize seamless procedural old-growth oak bark with moss, peeling paper-birch bark, and flaky redwood pine bark PBR textures",
	Define:  tmsbkDefine,
}

type tmsbkRGB struct {
	r, g, b float64
}

type tmsbkPalette struct {
	oakRidge       tmsbkRGB
	oakMid         tmsbkRGB
	oakFurrow      tmsbkRGB
	birchPaper     tmsbkRGB
	birchShadow    tmsbkRGB
	birchInner     tmsbkRGB
	birchLenticel  tmsbkRGB
	pineScale      tmsbkRGB
	pineScaleLight tmsbkRGB
	pineHeart      tmsbkRGB
	pineCrevice    tmsbkRGB
	mossBase       tmsbkRGB
	mossTip        tmsbkRGB
	lichen         tmsbkRGB
}

type tmsbkOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tmsbkOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tmsbkResult struct {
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

type tmsbkMaps struct {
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

type tmsbkSample struct {
	albedo    tmsbkRGB
	height    float64
	roughness float64
	cavity    float64
}

func tmsbkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", tmsbkDefaultStyle, "tree bark surface `style` ("+strings.Join(tmsbkStyles, ", ")+")")
	size := clikit.SizeVar(fs, tmsbkDefaultSize, tmsbkMinSize, tmsbkMaxSize)
	fs.IntVar(&repeat, "repeat", tmsbkDefaultRepeat, fmt.Sprintf("pattern tile `repeats` per edge (%d..%d)", tmsbkMinRepeat, tmsbkMaxRepeat))
	fs.StringVar(&tint, "tint", tmsbkDefaultTint, "woodland bark and moss `tint` ("+strings.Join(tmsbkTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tmsbkDefaultWear, "moss and lichen growth coverage `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", tmsbkDefaultSeed, "deterministic integer `seed` for surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex mossybark takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex mossybark requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tmsbkIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tmsbkStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tmsbkIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tmsbkTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tmsbkMinRepeat || repeat > tmsbkMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tmsbkMinRepeat, tmsbkMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tmsbkOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tmsbkSynthesize(opts)
		paths := tmsbkResolvePaths(outPrefix)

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
			if err := tmsbkWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tmsbkResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texmossybark"},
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

func tmsbkIsValidStyle(s string) bool {
	for _, v := range tmsbkStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tmsbkIsValidTint(t string) bool {
	for _, v := range tmsbkTints {
		if t == v {
			return true
		}
	}
	return false
}

func tmsbkLookupPalette(tint string) tmsbkPalette {
	switch tint {
	case "emerald":
		return tmsbkPalette{
			oakRidge:       tmsbkRGB{0.27, 0.23, 0.19},
			oakMid:         tmsbkRGB{0.17, 0.14, 0.11},
			oakFurrow:      tmsbkRGB{0.07, 0.06, 0.05},
			birchPaper:     tmsbkRGB{0.79, 0.78, 0.74},
			birchShadow:    tmsbkRGB{0.58, 0.56, 0.51},
			birchInner:     tmsbkRGB{0.46, 0.28, 0.16},
			birchLenticel:  tmsbkRGB{0.15, 0.13, 0.11},
			pineScale:      tmsbkRGB{0.36, 0.19, 0.12},
			pineScaleLight: tmsbkRGB{0.48, 0.27, 0.17},
			pineHeart:      tmsbkRGB{0.52, 0.26, 0.13},
			pineCrevice:    tmsbkRGB{0.11, 0.06, 0.04},
			mossBase:       tmsbkRGB{0.10, 0.34, 0.11},
			mossTip:        tmsbkRGB{0.26, 0.54, 0.16},
			lichen:         tmsbkRGB{0.50, 0.58, 0.47},
		}
	case "autumn":
		return tmsbkPalette{
			oakRidge:       tmsbkRGB{0.37, 0.28, 0.20},
			oakMid:         tmsbkRGB{0.25, 0.18, 0.12},
			oakFurrow:      tmsbkRGB{0.11, 0.07, 0.05},
			birchPaper:     tmsbkRGB{0.84, 0.79, 0.70},
			birchShadow:    tmsbkRGB{0.65, 0.57, 0.46},
			birchInner:     tmsbkRGB{0.56, 0.32, 0.16},
			birchLenticel:  tmsbkRGB{0.20, 0.14, 0.10},
			pineScale:      tmsbkRGB{0.47, 0.23, 0.13},
			pineScaleLight: tmsbkRGB{0.61, 0.33, 0.18},
			pineHeart:      tmsbkRGB{0.64, 0.34, 0.15},
			pineCrevice:    tmsbkRGB{0.15, 0.07, 0.04},
			mossBase:       tmsbkRGB{0.22, 0.30, 0.11},
			mossTip:        tmsbkRGB{0.42, 0.46, 0.16},
			lichen:         tmsbkRGB{0.60, 0.58, 0.43},
		}
	case "lichen":
		return tmsbkPalette{
			oakRidge:       tmsbkRGB{0.36, 0.34, 0.31},
			oakMid:         tmsbkRGB{0.24, 0.22, 0.20},
			oakFurrow:      tmsbkRGB{0.10, 0.09, 0.08},
			birchPaper:     tmsbkRGB{0.85, 0.85, 0.82},
			birchShadow:    tmsbkRGB{0.66, 0.66, 0.63},
			birchInner:     tmsbkRGB{0.49, 0.33, 0.22},
			birchLenticel:  tmsbkRGB{0.19, 0.18, 0.17},
			pineScale:      tmsbkRGB{0.39, 0.24, 0.18},
			pineScaleLight: tmsbkRGB{0.50, 0.34, 0.26},
			pineHeart:      tmsbkRGB{0.51, 0.29, 0.17},
			pineCrevice:    tmsbkRGB{0.13, 0.08, 0.06},
			mossBase:       tmsbkRGB{0.17, 0.30, 0.18},
			mossTip:        tmsbkRGB{0.32, 0.45, 0.28},
			lichen:         tmsbkRGB{0.62, 0.69, 0.62},
		}
	case "charred":
		return tmsbkPalette{
			oakRidge:       tmsbkRGB{0.19, 0.17, 0.15},
			oakMid:         tmsbkRGB{0.12, 0.10, 0.09},
			oakFurrow:      tmsbkRGB{0.04, 0.04, 0.04},
			birchPaper:     tmsbkRGB{0.64, 0.61, 0.57},
			birchShadow:    tmsbkRGB{0.40, 0.38, 0.35},
			birchInner:     tmsbkRGB{0.34, 0.20, 0.12},
			birchLenticel:  tmsbkRGB{0.08, 0.07, 0.07},
			pineScale:      tmsbkRGB{0.25, 0.14, 0.10},
			pineScaleLight: tmsbkRGB{0.36, 0.20, 0.14},
			pineHeart:      tmsbkRGB{0.42, 0.21, 0.11},
			pineCrevice:    tmsbkRGB{0.06, 0.04, 0.03},
			mossBase:       tmsbkRGB{0.13, 0.27, 0.11},
			mossTip:        tmsbkRGB{0.25, 0.41, 0.16},
			lichen:         tmsbkRGB{0.45, 0.49, 0.42},
		}
	default: // forest
		return tmsbkPalette{
			oakRidge:       tmsbkRGB{0.34, 0.28, 0.22},
			oakMid:         tmsbkRGB{0.22, 0.17, 0.13},
			oakFurrow:      tmsbkRGB{0.09, 0.07, 0.05},
			birchPaper:     tmsbkRGB{0.84, 0.82, 0.77},
			birchShadow:    tmsbkRGB{0.64, 0.60, 0.54},
			birchInner:     tmsbkRGB{0.52, 0.31, 0.18},
			birchLenticel:  tmsbkRGB{0.17, 0.14, 0.12},
			pineScale:      tmsbkRGB{0.42, 0.21, 0.13},
			pineScaleLight: tmsbkRGB{0.55, 0.30, 0.19},
			pineHeart:      tmsbkRGB{0.59, 0.30, 0.14},
			pineCrevice:    tmsbkRGB{0.13, 0.07, 0.04},
			mossBase:       tmsbkRGB{0.13, 0.31, 0.12},
			mossTip:        tmsbkRGB{0.29, 0.49, 0.18},
			lichen:         tmsbkRGB{0.55, 0.61, 0.51},
		}
	}
}

func tmsbkResolvePaths(outPrefix string) tmsbkOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tmsbkOutputPaths{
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
	return tmsbkOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tmsbkWritePNG(path string, img *image.NRGBA) error {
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

func tmsbkSynthesize(opts tmsbkOptions) tmsbkMaps {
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

	pal := tmsbkLookupPalette(opts.Tint)
	seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	var sumLuma, sumRough float64

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := tmsbkEvalSurface(u, v, opts, pal, seed)

			idx := y*w + x
			heights[idx] = s.height
			cavities[idx] = s.cavity

			rC := tmsbkClamp01(s.albedo.r)
			gC := tmsbkClamp01(s.albedo.g)
			bC := tmsbkClamp01(s.albedo.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tmsbkToByte(rC),
				G: tmsbkToByte(gC),
				B: tmsbkToByte(bC),
				A: 255,
			})

			h8 := tmsbkToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			ro := tmsbkClamp01(s.roughness)
			ro8 := tmsbkToByte(ro)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ro8, G: ro8, B: ro8, A: 255})

			luma := 0.2126*rC + 0.7152*gC + 0.0722*bC
			albedoLuma[idx] = luma
			sumLuma += luma
			sumRough += ro
		}
	}

	normalStrength := 4.4
	aoStrength := 1.65
	switch opts.Style {
	case "birch":
		normalStrength = 2.6
		aoStrength = 1.15
	case "pine":
		normalStrength = 4.0
		aoStrength = 1.50
	}

	// Each axis spans one tile, so the slope along it scales with that side.
	gradScaleX := max(normalStrength*(float64(w)/256.0), 1.1)
	gradScaleY := max(normalStrength*(float64(h)/256.0), 1.1)

	// The occlusion radii are isotropic in pixels, so they follow the shorter side.
	aoR1 := tmsbkMaxInt(1, min(w, h)/64)
	aoR2 := tmsbkMaxInt(2, min(w, h)/24)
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
				R: tmsbkToByte(nx*0.5 + 0.5),
				G: tmsbkToByte(ny*0.5 + 0.5),
				B: tmsbkToByte(nz*0.5 + 0.5),
				A: 255,
			})

			occ := tmsbkSampleAO(heights, w, h, x, y, hC, aoR1)*0.6 +
				tmsbkSampleAO(heights, w, h, x, y, hC, aoR2)*0.4
			aoVal := tmsbkClamp01(1.0 - occ*aoStrength - cavities[idx]*0.52)
			ao8 := tmsbkToByte(aoVal)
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
	return tmsbkMaps{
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

func tmsbkSampleAO(heights []float64, w, h, x, y int, centerH float64, r int) float64 {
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

func tmsbkEvalSurface(u, v float64, opts tmsbkOptions, pal tmsbkPalette, seed uint64) tmsbkSample {
	switch opts.Style {
	case "birch":
		return tmsbkEvalBirch(u, v, opts, pal, seed)
	case "pine":
		return tmsbkEvalPine(u, v, opts, pal, seed)
	default:
		return tmsbkEvalOak(u, v, opts, pal, seed)
	}
}

// tmsbkEvalOak models deeply furrowed old-growth oak trunk bark with meandering
// vertical ridges, transverse bark checks, velvety emerald moss nestled in
// deep crevices, and pale crustose lichen flecks on weathered ridge crests.
func tmsbkEvalOak(u, v float64, opts tmsbkOptions, pal tmsbkPalette, seed uint64) tmsbkSample {
	rep := opts.Repeat
	// Organic meandering warp along the vertical grain direction.
	warpU := (tmsbkFBM(u, v, rep*2, rep, 3, seed+101) - 0.5) * 0.085
	warpV := (tmsbkFBM(u, v, rep, rep*2, 3, seed+137) - 0.5) * 0.035
	wu := u + warpU
	wv := v + warpV

	// Primary elongated vertical Voronoi plates form interlocking oak bark ridges and deep V-furrows.
	f1A, f2A, randA := tmsbkVoronoi(wu, wv, rep*3, rep, 0.86, seed+211)
	edgeDistA := f2A - f1A
	furrowPrimary := 1.0 - tmsbkSmoothstep(0.02, 0.24, edgeDistA)
	ridgeProfile := tmsbkSmoothstep(0.03, 0.34, edgeDistA)

	// Secondary finer vertical fissures split wide ridges.
	f1B, f2B, _ := tmsbkVoronoi(wu, wv, rep*6, rep*2, 0.80, seed+307)
	furrowSecondary := (1.0 - tmsbkSmoothstep(0.01, 0.16, f2B-f1B)) * 0.55

	// Horizontal transverse cracks break ridges into craggy bark blocks.
	crossCrackNoise := tmsbkFBM(wu, wv, rep*2, rep*5, 3, seed+409)
	crossCrack := (1.0 - tmsbkSmoothstep(0.0, 0.14, math.Abs(crossCrackNoise-0.5))) * ridgeProfile * 0.42

	// Fibrous vertical bark grain and coarse weathered relief.
	grain := tmsbkFBM(wu, wv, rep*12, rep*3, 4, seed+521)
	ridgeCrag := tmsbkFBM(wu, wv, rep*4, rep*2, 4, seed+613)

	furrow := tmsbkClamp01(math.Max(furrowPrimary, furrowSecondary*0.85) + crossCrack*0.55)
	barkH := 0.10 + (1.0-furrow)*0.62 + ridgeProfile*(0.10+(randA-0.5)*0.10) + (grain-0.5)*0.09 + (ridgeCrag-0.5)*0.08 - crossCrack*0.14
	barkH = tmsbkClamp01(barkH)

	// Moss colonies thrive in moist furrows and sheltered ridge shoulders, driven by -wear.
	mossPatch := tmsbkFBM(u, v, rep*2, rep*2, 4, seed+701)
	mossTuft := tmsbkFBM(u, v, rep*16, rep*16, 3, seed+757)
	mossField := furrow*0.64 + mossPatch*0.48 + (1.0-ridgeProfile)*0.20 + (mossTuft-0.5)*0.14
	mossMask := tmsbkWearMask(mossField, opts.Wear)

	// Pale crustose lichen speckles on exposed weathered ridge faces.
	lichenPatch := tmsbkFBM(u, v, rep*3, rep*3, 4, seed+821)
	lichenMicro := tmsbkFBM(u, v, rep*10, rep*10, 3, seed+863)
	lichenField := ridgeProfile*0.52 + lichenPatch*0.46 + lichenMicro*0.24 - mossMask*0.65
	lichenMask := tmsbkWearMask(lichenField, opts.Wear*0.72) * 0.65

	// Combine bark, moss, and lichen colors.
	barkTone := tmsbkClamp01(0.20 + ridgeProfile*0.55 + (randA-0.5)*0.18 + (grain-0.5)*0.18)
	col := tmsbkMixRGB(pal.oakFurrow, pal.oakMid, tmsbkClamp01(1.0-furrow*0.92))
	col = tmsbkMixRGB(col, pal.oakRidge, barkTone*(1.0-furrow*0.75))

	mossCol := tmsbkMixRGB(pal.mossBase, pal.mossTip, tmsbkClamp01(0.25+mossTuft*0.70))
	col = tmsbkMixRGB(col, mossCol, mossMask*0.90)
	col = tmsbkMixRGB(col, pal.lichen, lichenMask*0.72)

	// Moss tufts slightly plump up crevices.
	height := tmsbkClamp01(barkH + mossMask*(0.06+mossTuft*0.07) + lichenMask*0.02)

	// Weathered bark is matte; velvety moss is even rougher.
	rough := 0.72 + furrow*0.14 + (1.0-grain)*0.07 + mossMask*0.16 + lichenMask*0.08
	rough = tmsbkClamp01(rough)

	cavity := tmsbkClamp01(furrow*0.82*(1.0-mossMask*0.35) + crossCrack*0.40)
	return tmsbkSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tmsbkEvalBirch models peeling white paper-birch bark with dark horizontal
// lenticel dashes, curling papery strata revealing warm amber inner bark,
// weathered dark bark knots, and mossy lichen growth along peel seams.
func tmsbkEvalBirch(u, v float64, opts tmsbkOptions, pal tmsbkPalette, seed uint64) tmsbkSample {
	rep := opts.Repeat

	// Gentle wavy horizontal strata warp for organic paper-bark layers.
	warpV := (tmsbkFBM(u, v, rep*2, rep*2, 3, seed+109) - 0.5) * 0.045
	wv := v + warpV

	// Horizontal papery grain and subtle ivory tonal banding.
	paperBand := tmsbkFBM(u, wv, rep, rep*6, 3, seed+173)
	paperGrain := tmsbkFBM(u, wv, rep*10, rep*4, 4, seed+229)

	// Characteristic dark horizontal lenticels (stretched thin dashes).
	f1L, _, randL := tmsbkVoronoi(u, wv, rep*2, rep*12, 0.88, seed+311)
	lenticelNoise := tmsbkFBM(u, wv, rep*3, rep*14, 3, seed+353)
	lenticelCore := 1.0 - tmsbkSmoothstep(0.10, 0.34, f1L)
	lenticelMask := tmsbkClamp01(lenticelCore * tmsbkSmoothstep(0.36, 0.66, lenticelNoise+randL*0.28))

	// Peeling papery curls: periodic horizontal bands with torn scalloped edges.
	peelField := tmsbkFBM(u, wv, rep*2, rep*3, 4, seed+419)
	peelThreshold := 0.58 - opts.Wear*0.08
	exposedInner := tmsbkSmoothstep(peelThreshold, peelThreshold+0.07, peelField)
	// Raised curling paper lip right along the tear boundary.
	curlLip := tmsbkSmoothstep(peelThreshold-0.06, peelThreshold-0.01, peelField) *
		(1.0 - tmsbkSmoothstep(peelThreshold-0.01, peelThreshold+0.03, peelField))
	// Thin crevice shadow tucked immediately under the curling lip.
	curlCrevice := tmsbkSmoothstep(peelThreshold-0.015, peelThreshold+0.01, peelField) *
		(1.0 - tmsbkSmoothstep(peelThreshold+0.01, peelThreshold+0.055, peelField))

	// Occasional dark weathered bark knots/splits.
	knotNoise := tmsbkFBM(u, v, rep*2, rep*2, 4, seed+503)
	knotMask := tmsbkSmoothstep(0.74, 0.86, knotNoise) * (1.0 - exposedInner*0.5)

	// Height combines smooth outer paper, raised peel curl, recessed amber inner bark, and lenticel grooves.
	barkH := 0.62 + (paperBand-0.5)*0.06 + (paperGrain-0.5)*0.04 + curlLip*0.24 - exposedInner*0.26 - lenticelMask*0.08 - knotMask*0.18 - curlCrevice*0.10
	barkH = tmsbkClamp01(barkH)

	// Moss and foliose lichen cling to peel edges, dark knots, and damp pockets.
	mossPatch := tmsbkFBM(u, v, rep*2, rep*2, 4, seed+607)
	mossTuft := tmsbkFBM(u, v, rep*14, rep*14, 3, seed+653)
	mossField := curlCrevice*0.58 + knotMask*0.55 + exposedInner*0.25 + mossPatch*0.48 + (mossTuft-0.5)*0.12
	mossMask := tmsbkWearMask(mossField, opts.Wear*0.90)

	lichenPatch := tmsbkFBM(u, v, rep*3, rep*3, 4, seed+719)
	lichenField := (1.0-exposedInner)*0.32 + lichenPatch*0.58 + (mossTuft-0.5)*0.15 - mossMask*0.55
	lichenMask := tmsbkWearMask(lichenField, opts.Wear*0.85) * 0.70

	// Layer albedo colors: chalky paper -> horizontal lenticels -> warm inner bark -> dark knots -> moss & lichen.
	col := tmsbkMixRGB(pal.birchShadow, pal.birchPaper, tmsbkClamp01(0.45+paperBand*0.45+(paperGrain-0.5)*0.15))
	col = tmsbkMixRGB(col, pal.birchLenticel, lenticelMask*0.85)
	col = tmsbkMixRGB(col, pal.birchInner, exposedInner*0.92)
	col = tmsbkMixRGB(col, pal.birchPaper, curlLip*0.65)
	col = tmsbkMixRGB(col, pal.birchLenticel, knotMask*0.78)

	mossCol := tmsbkMixRGB(pal.mossBase, pal.mossTip, tmsbkClamp01(0.28+mossTuft*0.68))
	col = tmsbkMixRGB(col, mossCol, mossMask*0.88)
	col = tmsbkMixRGB(col, pal.lichen, lichenMask*0.68)

	height := tmsbkClamp01(barkH + mossMask*(0.05+mossTuft*0.05) + lichenMask*0.015)

	// Smooth papery birch bark is moderately satin-matte; exposed inner bark, knots, and moss are noticeably rougher.
	rough := 0.56 + (1.0-paperGrain)*0.08 + lenticelMask*0.14 + exposedInner*0.22 + knotMask*0.24 + mossMask*0.28 + lichenMask*0.18
	rough = tmsbkClamp01(rough)

	cavity := tmsbkClamp01(curlCrevice*0.75 + knotMask*0.55 + lenticelMask*0.28 + exposedInner*0.22)
	return tmsbkSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tmsbkEvalPine models flaky red-brown redwood pine bark with interlocking
// terraced scale plates, layered flaky sub-laminae, warm cinnamon inner
// fissures, and emerald moss tucked between plates.
func tmsbkEvalPine(u, v float64, opts tmsbkOptions, pal tmsbkPalette, seed uint64) tmsbkSample {
	rep := opts.Repeat

	// Moderate vertical-biased warp so flaky plates interlock naturally.
	warpU := (tmsbkFBM(u, v, rep*2, rep*2, 3, seed+127) - 0.5) * 0.06
	warpV := (tmsbkFBM(u, v, rep*2, rep, 3, seed+163) - 0.5) * 0.045
	wu := u + warpU
	wv := v + warpV

	// Primary interlocking flaky plates (slightly taller than wide).
	f1A, f2A, randA := tmsbkVoronoi(wu, wv, rep*3, rep*2, 0.88, seed+241)
	plateEdge := f2A - f1A
	crevice := 1.0 - tmsbkSmoothstep(0.015, 0.16, plateEdge)
	plateBevel := tmsbkSmoothstep(0.02, 0.22, plateEdge)

	// Secondary flaky sub-scales overlapping inside each primary plate.
	f1B, f2B, randB := tmsbkVoronoi(wu, wv, rep*6, rep*4, 0.84, seed+337)
	subCrevice := (1.0 - tmsbkSmoothstep(0.01, 0.12, f2B-f1B)) * plateBevel * 0.45

	// Concentric flaking laminae step along plate edges.
	flakyStep := 0.5 + 0.5*math.Sin(plateEdge*26.0+randA*6.283185307179586)
	flakyLayer := flakyStep * (1.0 - tmsbkSmoothstep(0.08, 0.36, plateEdge)) * plateBevel

	// Vertical fibrous woody texture on each scale.
	fiber := tmsbkFBM(wu, wv, rep*14, rep*4, 4, seed+449)
	plateVar := tmsbkFBM(wu, wv, rep*4, rep*4, 3, seed+547)

	// Terraced elevation per plate for shingled flaky redwood relief.
	terrace := 0.45 + randA*0.32 + randB*0.10
	barkH := 0.12 + plateBevel*terrace*0.66 - crevice*0.26 - subCrevice*0.14 + flakyLayer*0.06 + (fiber-0.5)*0.07
	barkH = tmsbkClamp01(barkH)

	// Moss grows in the sheltered crevices between pine plates; dry lichen dusts outer plate rims.
	mossPatch := tmsbkFBM(u, v, rep*2, rep*2, 4, seed+631)
	mossTuft := tmsbkFBM(u, v, rep*15, rep*15, 3, seed+683)
	mossField := crevice*0.68 + subCrevice*0.35 + mossPatch*0.46 + (mossTuft-0.5)*0.14
	mossMask := tmsbkWearMask(mossField, opts.Wear)

	lichenPatch := tmsbkFBM(u, v, rep*3, rep*3, 4, seed+743)
	lichenField := plateBevel*0.45 + flakyLayer*0.28 + lichenPatch*0.48 - mossMask*0.60
	lichenMask := tmsbkWearMask(lichenField, opts.Wear*0.68) * 0.58

	// Red-brown flaky plates with brighter cinnamon heartwood peeking through fresh flakes and dark umber crevices.
	plateCol := tmsbkMixRGB(pal.pineScale, pal.pineScaleLight, tmsbkClamp01(randA*0.65+plateVar*0.35+(fiber-0.5)*0.15))
	plateCol = tmsbkMixRGB(plateCol, pal.pineHeart, flakyLayer*0.42+subCrevice*0.50)
	col := tmsbkMixRGB(pal.pineCrevice, plateCol, tmsbkClamp01(1.0-crevice*0.92))

	mossCol := tmsbkMixRGB(pal.mossBase, pal.mossTip, tmsbkClamp01(0.24+mossTuft*0.72))
	col = tmsbkMixRGB(col, mossCol, mossMask*0.90)
	col = tmsbkMixRGB(col, pal.lichen, lichenMask*0.66)

	height := tmsbkClamp01(barkH + mossMask*(0.06+mossTuft*0.06) + lichenMask*0.015)

	rough := 0.70 + crevice*0.16 + subCrevice*0.08 + (1.0-fiber)*0.08 + mossMask*0.18 + lichenMask*0.10
	rough = tmsbkClamp01(rough)

	cavity := tmsbkClamp01(crevice*0.84*(1.0-mossMask*0.35) + subCrevice*0.48)
	return tmsbkSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

func tmsbkWearMask(field, wear float64) float64 {
	if wear <= 0.001 {
		return 0
	}
	threshold := tmsbkLerp(0.96, 0.26, wear)
	return tmsbkSmoothstep(threshold-0.14, threshold+0.14, field) * tmsbkClamp01(0.35+0.65*wear)
}

func tmsbkVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2, cellRand float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	u = u - math.Floor(u)
	v = v - math.Floor(v)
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
			jx := 0.5 + (tmsbkHash2(uint64(cx), uint64(cy), seed^0x1111)-0.5)*jitter
			jy := 0.5 + (tmsbkHash2(uint64(cx), uint64(cy), seed^0x2222)-0.5)*jitter
			rx := float64(dx) + jx - fx
			ry := float64(dy) + jy - fy
			d := math.Hypot(rx, ry)
			if d < f1 {
				f2 = f1
				f1 = d
				cellRand = tmsbkHash2(uint64(cx), uint64(cy), seed^0x3333)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellRand
}

func tmsbkFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * tmsbkPeriodicNoise(u, v, px, py, seed+uint64(i)*0x9e3779b9)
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

func tmsbkPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	u = u - math.Floor(u)
	v = v - math.Floor(v)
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

	n00 := tmsbkHash2(uint64(x0), uint64(y0), seed)
	n10 := tmsbkHash2(uint64(x1), uint64(y0), seed)
	n01 := tmsbkHash2(uint64(x0), uint64(y1), seed)
	n11 := tmsbkHash2(uint64(x1), uint64(y1), seed)

	nx0 := tmsbkLerp(n00, n10, sx)
	nx1 := tmsbkLerp(n01, n11, sx)
	return tmsbkLerp(nx0, nx1, sy)
}

func tmsbkHash2(x, y, seed uint64) float64 {
	h := x*0x9e3779b185ebca87 ^ y*0xc2b2ae3d27d4eb4f ^ seed*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tmsbkMixRGB(a, b tmsbkRGB, t float64) tmsbkRGB {
	t = tmsbkClamp01(t)
	return tmsbkRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tmsbkLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tmsbkClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tmsbkSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tmsbkClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tmsbkToByte(v float64) uint8 {
	v = tmsbkClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tmsbkMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
