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
	tmsstDefaultSize   = 512
	tmsstMinSize       = 16
	tmsstMaxSize       = 4096
	tmsstDefaultRepeat = 4
	tmsstMinRepeat     = 1
	tmsstMaxRepeat     = 16
	tmsstDefaultStyle  = "temple"
	tmsstDefaultTint   = "jungle"
	tmsstDefaultWear   = 0.45
	tmsstDefaultSeed   = int64(42)
)

var tmsstStyles = []string{"temple", "fieldstone", "dungeon"}
var tmsstTints = []string{"jungle", "granite", "sandstone", "slate", "limestone"}

var TexmossystoneCommand = &clikit.Command{
	Name:    "texmossystone",
	Summary: "Synthesize seamless procedural overgrown mossy ruin stone, temple masonry, fieldstone wall, and damp dungeon cobble PBR textures",
	Define:  tmsstDefine,
}

type tmsstRGB struct {
	r, g, b float64
}

type tmsstPalette struct {
	stoneBase  tmsstRGB
	stoneLight tmsstRGB
	stoneDark  tmsstRGB
	mortar     tmsstRGB
	mossDeep   tmsstRGB
	mossLush   tmsstRGB
	mossTip    tmsstRGB
	lichen     tmsstRGB
	damp       tmsstRGB
}

type tmsstOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tmsstOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tmsstResult struct {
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

type tmsstMaps struct {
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

type tmsstSample struct {
	albedo    tmsstRGB
	height    float64
	roughness float64
	cavity    float64
}

func tmsstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", tmsstDefaultStyle, "mossy stone masonry `style` ("+strings.Join(tmsstStyles, ", ")+")")
	size := clikit.SizeVar(fs, tmsstDefaultSize, tmsstMinSize, tmsstMaxSize)
	fs.IntVar(&repeat, "repeat", tmsstDefaultRepeat, fmt.Sprintf("masonry pattern tile `repeats` per edge (%d..%d)", tmsstMinRepeat, tmsstMaxRepeat))
	fs.StringVar(&tint, "tint", tmsstDefaultTint, "stone and moss color `tint` ("+strings.Join(tmsstTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tmsstDefaultWear, "moss, lichen, and overgrowth `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", tmsstDefaultSeed, "deterministic integer `seed` for surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex mossystone takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex mossystone requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tmsstIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tmsstStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tmsstIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tmsstTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tmsstMinRepeat || repeat > tmsstMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tmsstMinRepeat, tmsstMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tmsstOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tmsstSynthesize(opts)
		paths := tmsstResolvePaths(outPrefix)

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
			if err := tmsstWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tmsstResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texmossystone"},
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

func tmsstIsValidStyle(s string) bool {
	for _, v := range tmsstStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tmsstIsValidTint(t string) bool {
	for _, v := range tmsstTints {
		if t == v {
			return true
		}
	}
	return false
}

func tmsstLookupPalette(tint string) tmsstPalette {
	switch tint {
	case "granite":
		return tmsstPalette{
			stoneBase:  tmsstRGB{0.40, 0.42, 0.44},
			stoneLight: tmsstRGB{0.58, 0.60, 0.62},
			stoneDark:  tmsstRGB{0.21, 0.23, 0.25},
			mortar:     tmsstRGB{0.12, 0.13, 0.12},
			mossDeep:   tmsstRGB{0.10, 0.21, 0.09},
			mossLush:   tmsstRGB{0.20, 0.36, 0.14},
			mossTip:    tmsstRGB{0.34, 0.49, 0.21},
			lichen:     tmsstRGB{0.58, 0.64, 0.50},
			damp:       tmsstRGB{0.11, 0.13, 0.14},
		}
	case "sandstone":
		return tmsstPalette{
			stoneBase:  tmsstRGB{0.56, 0.47, 0.35},
			stoneLight: tmsstRGB{0.72, 0.63, 0.49},
			stoneDark:  tmsstRGB{0.34, 0.27, 0.19},
			mortar:     tmsstRGB{0.18, 0.15, 0.11},
			mossDeep:   tmsstRGB{0.13, 0.23, 0.09},
			mossLush:   tmsstRGB{0.25, 0.39, 0.15},
			mossTip:    tmsstRGB{0.40, 0.51, 0.22},
			lichen:     tmsstRGB{0.66, 0.67, 0.46},
			damp:       tmsstRGB{0.19, 0.16, 0.11},
		}
	case "slate":
		return tmsstPalette{
			stoneBase:  tmsstRGB{0.26, 0.29, 0.33},
			stoneLight: tmsstRGB{0.39, 0.43, 0.47},
			stoneDark:  tmsstRGB{0.13, 0.15, 0.18},
			mortar:     tmsstRGB{0.08, 0.09, 0.10},
			mossDeep:   tmsstRGB{0.08, 0.19, 0.08},
			mossLush:   tmsstRGB{0.17, 0.34, 0.13},
			mossTip:    tmsstRGB{0.30, 0.46, 0.19},
			lichen:     tmsstRGB{0.49, 0.57, 0.47},
			damp:       tmsstRGB{0.07, 0.09, 0.11},
		}
	case "limestone":
		return tmsstPalette{
			stoneBase:  tmsstRGB{0.62, 0.59, 0.52},
			stoneLight: tmsstRGB{0.77, 0.74, 0.66},
			stoneDark:  tmsstRGB{0.40, 0.38, 0.32},
			mortar:     tmsstRGB{0.22, 0.21, 0.17},
			mossDeep:   tmsstRGB{0.14, 0.25, 0.10},
			mossLush:   tmsstRGB{0.26, 0.42, 0.16},
			mossTip:    tmsstRGB{0.41, 0.55, 0.24},
			lichen:     tmsstRGB{0.69, 0.72, 0.55},
			damp:       tmsstRGB{0.24, 0.23, 0.19},
		}
	default: // jungle
		return tmsstPalette{
			stoneBase:  tmsstRGB{0.44, 0.43, 0.38},
			stoneLight: tmsstRGB{0.60, 0.58, 0.50},
			stoneDark:  tmsstRGB{0.24, 0.24, 0.20},
			mortar:     tmsstRGB{0.12, 0.13, 0.09},
			mossDeep:   tmsstRGB{0.09, 0.22, 0.07},
			mossLush:   tmsstRGB{0.19, 0.39, 0.12},
			mossTip:    tmsstRGB{0.34, 0.53, 0.19},
			lichen:     tmsstRGB{0.58, 0.65, 0.45},
			damp:       tmsstRGB{0.13, 0.15, 0.11},
		}
	}
}

func tmsstResolvePaths(outPrefix string) tmsstOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tmsstOutputPaths{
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
	return tmsstOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tmsstWritePNG(path string, img *image.NRGBA) error {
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

func tmsstSynthesize(opts tmsstOptions) tmsstMaps {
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

	pal := tmsstLookupPalette(opts.Tint)
	seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	var sumLuma, sumRough float64

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := tmsstEvalSurface(u, v, opts, pal, seed)

			idx := y*w + x
			heights[idx] = s.height
			cavities[idx] = s.cavity

			rC := tmsstClamp01(s.albedo.r)
			gC := tmsstClamp01(s.albedo.g)
			bC := tmsstClamp01(s.albedo.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tmsstToByte(rC),
				G: tmsstToByte(gC),
				B: tmsstToByte(bC),
				A: 255,
			})

			h8 := tmsstToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			ro := tmsstClamp01(s.roughness)
			ro8 := tmsstToByte(ro)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ro8, G: ro8, B: ro8, A: 255})

			luma := 0.2126*rC + 0.7152*gC + 0.0722*bC
			albedoLuma[idx] = luma
			sumLuma += luma
			sumRough += ro
		}
	}

	normalStrength := 3.8
	aoStrength := 1.45
	switch opts.Style {
	case "fieldstone":
		normalStrength = 4.5
		aoStrength = 1.75
	case "dungeon":
		normalStrength = 4.1
		aoStrength = 1.60
	}

	// Each axis spans one tile, so the slope along it scales with that side.
	gradScaleX := max(normalStrength*(float64(w)/256.0), 1.15)
	gradScaleY := max(normalStrength*(float64(h)/256.0), 1.15)

	// The occlusion radii are isotropic in pixels, so they follow the shorter side.
	aoR1 := tmsstMaxInt(1, min(w, h)/64)
	aoR2 := tmsstMaxInt(2, min(w, h)/24)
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
				R: tmsstToByte(nx*0.5 + 0.5),
				G: tmsstToByte(ny*0.5 + 0.5),
				B: tmsstToByte(nz*0.5 + 0.5),
				A: 255,
			})

			occ := tmsstSampleAO(heights, w, h, x, y, hC, aoR1)*0.6 +
				tmsstSampleAO(heights, w, h, x, y, hC, aoR2)*0.4
			aoVal := tmsstClamp01(1.0 - occ*aoStrength - cavities[idx]*0.55)
			ao8 := tmsstToByte(aoVal)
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
	return tmsstMaps{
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

func tmsstSampleAO(heights []float64, w, h, x, y int, centerH float64, r int) float64 {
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

func tmsstEvalSurface(u, v float64, opts tmsstOptions, pal tmsstPalette, seed uint64) tmsstSample {
	switch opts.Style {
	case "fieldstone":
		return tmsstEvalFieldstone(u, v, opts, pal, seed)
	case "dungeon":
		return tmsstEvalDungeon(u, v, opts, pal, seed)
	default:
		return tmsstEvalTemple(u, v, opts, pal, seed)
	}
}

// tmsstEvalTemple synthesizes ancient jungle temple cut-stone ashlar blocks
// with chiseled bevels, weathering fractures, deep mortar joints, and lush
// crevice moss spilling out onto worn block edges.
func tmsstEvalTemple(u, v float64, opts tmsstOptions, pal tmsstPalette, seed uint64) tmsstSample {
	cols := opts.Repeat
	rows := opts.Repeat * 2 // Always even so half-block running-bond stagger wraps seamlessly.

	// Subtle periodic domain warp gives hand-cut stone edges organic irregularity.
	warpFreq := opts.Repeat * 3
	wx := (tmsstFBM(u, v, warpFreq, warpFreq, 3, seed+101) - 0.5) * (0.032 / float64(opts.Repeat))
	wy := (tmsstFBM(u, v, warpFreq, warpFreq, 3, seed+197) - 0.5) * (0.024 / float64(opts.Repeat))
	wu := tmsstWrap01(u + wx)
	wv := tmsstWrap01(v + wy)

	gy := wv * float64(rows)
	rowIdx := ((int(math.Floor(gy)) % rows) + rows) % rows
	fy := gy - math.Floor(gy)

	stagger := 0.0
	if rowIdx%2 == 1 {
		stagger = 0.5
	}
	gx := wu*float64(cols) + stagger
	colIdx := ((int(math.Floor(gx)) % cols) + cols) % cols
	fx := gx - math.Floor(gx)

	// Per-block deterministic attributes.
	blockTone := tmsstHash2(uint64(colIdx), uint64(rowIdx), seed+307)
	blockHeightOff := (tmsstHash2(uint64(colIdx), uint64(rowIdx), seed+409) - 0.5) * 0.14
	blockTiltX := (tmsstHash2(uint64(colIdx), uint64(rowIdx), seed+521) - 0.5) * 0.08
	blockTiltY := (tmsstHash2(uint64(colIdx), uint64(rowIdx), seed+613) - 0.5) * 0.08

	// Normalize edge distances so horizontal and vertical joints have matching physical width.
	edgeX := math.Min(fx, 1.0-fx) * 2.0
	edgeY := math.Min(fy, 1.0-fy)
	edgeDist := math.Min(edgeX, edgeY)

	// Chipped edge roughness along joints.
	chipNoise := tmsstFBM(u, v, opts.Repeat*8, opts.Repeat*8, 4, seed+719)
	chippedDist := edgeDist - (chipNoise-0.5)*0.055

	jointWidth := 0.055
	bevelWidth := 0.135
	blockMask := tmsstSmoothstep(jointWidth*0.65, jointWidth+bevelWidth, chippedDist)
	creviceMask := 1.0 - tmsstSmoothstep(jointWidth*0.5, jointWidth*2.1, chippedDist)

	// Stone face relief: hand-chiseled grain, strata, pitting, and hairline cracks.
	macroRock := tmsstFBM(u, v, opts.Repeat*2, opts.Repeat*2, 4, seed+823)
	microGrain := tmsstFBM(u, v, opts.Repeat*6, opts.Repeat*6, 3, seed+929)
	chiselStreak := tmsstFBM(u, v, opts.Repeat*3, opts.Repeat*8, 3, seed+1031)
	cf1, cf2, _ := tmsstVoronoi(u, v, opts.Repeat*2, opts.Repeat*2, 0.85, seed+1151)
	crackLine := (1.0 - tmsstSmoothstep(0.0, 0.032, cf2-cf1)) * tmsstSmoothstep(0.42, 0.78, macroRock)

	blockFaceH := 0.68 + blockHeightOff +
		(fx-0.5)*blockTiltX + (fy-0.5)*blockTiltY +
		(macroRock-0.5)*0.11 + (microGrain-0.5)*0.045 +
		(chiselStreak-0.5)*0.03 - crackLine*0.14
	mortarH := 0.14 + (microGrain-0.5)*0.06
	stoneH := tmsstLerp(mortarH, blockFaceH, blockMask)

	// Stone albedo with per-block color shift, edge highlight, and crevice darkening.
	stoneCol := tmsstMixRGB(pal.stoneDark, pal.stoneBase, 0.35+0.65*blockTone)
	stoneCol = tmsstMixRGB(stoneCol, pal.stoneLight, tmsstSmoothstep(0.55, 0.92, macroRock)*0.42)
	stoneCol = tmsstMixRGB(stoneCol, pal.stoneDark, crackLine*0.52+(1.0-chiselStreak)*0.14)
	albedo := tmsstMixRGB(pal.mortar, stoneCol, blockMask)

	rough := tmsstLerp(0.90, 0.68+(1.0-microGrain)*0.18+crackLine*0.12, blockMask)
	cavity := tmsstClamp01(creviceMask*0.85 + crackLine*0.45)

	// Crevice moss: roots inside joints and creeps onto beveled stone shoulders.
	mossMacro := tmsstFBM(u, v, opts.Repeat*2, opts.Repeat*2, 4, seed+1277)
	mossTuft := tmsstFBM(u, v, opts.Repeat*6, opts.Repeat*6, 3, seed+1399)
	creviceReach := 1.0 - tmsstSmoothstep(jointWidth*0.4, jointWidth+0.09+opts.Wear*0.24, chippedDist)
	mossField := creviceReach*0.72 + mossMacro*0.50 + crackLine*0.28 + (mossTuft-0.5)*0.18
	mossMask := tmsstOvergrowthMask(mossField, opts.Wear)

	// Sparse crustose lichen patches on exposed stone faces.
	lichenNoise := tmsstFBM(u, v, opts.Repeat*5, opts.Repeat*5, 4, seed+1511)
	lichenMask := tmsstOvergrowthMask(lichenNoise*0.88+blockMask*0.24-creviceMask*0.5, opts.Wear*0.72) * blockMask * (1.0 - mossMask*0.8)

	mossCol := tmsstMixRGB(pal.mossDeep, pal.mossLush, tmsstSmoothstep(0.25, 0.78, mossMacro))
	mossCol = tmsstMixRGB(mossCol, pal.mossTip, tmsstSmoothstep(0.55, 0.92, mossTuft)*0.55)

	albedo = tmsstMixRGB(albedo, pal.lichen, lichenMask*0.58)
	albedo = tmsstMixRGB(albedo, mossCol, mossMask*0.92)

	// Moss cushions sit slightly proud of deep joints with fluffy micro-relief.
	mossH := math.Max(stoneH, mortarH+0.18) + (mossTuft-0.35)*0.11 + mossMask*0.07
	h := tmsstLerp(stoneH, mossH, mossMask*0.85) + lichenMask*0.015

	rough = tmsstLerp(rough, 0.87+microGrain*0.07, lichenMask*0.75)
	rough = tmsstLerp(rough, 0.88+mossTuft*0.09, mossMask)
	cavity = tmsstClamp01(cavity*(1.0-mossMask*0.30) + mossMask*(1.0-mossTuft)*0.22)

	return tmsstSample{
		albedo:    albedo,
		height:    tmsstClamp01(h),
		roughness: tmsstClamp01(rough),
		cavity:    cavity,
	}
}

// tmsstEvalFieldstone synthesizes a dry-stacked forest fieldstone wall with
// irregular rounded stones, deep soil-packed gaps, crustose lichen patches,
// and woodland moss cushioning the joints.
func tmsstEvalFieldstone(u, v float64, opts tmsstOptions, pal tmsstPalette, seed uint64) tmsstSample {
	px := opts.Repeat
	py := opts.Repeat * 2 // Horizontally elongated dry-stacked fieldstones.

	warpFreq := opts.Repeat * 3
	wx := (tmsstFBM(u, v, warpFreq, warpFreq, 3, seed+2011) - 0.5) * (0.045 / float64(opts.Repeat))
	wy := (tmsstFBM(u, v, warpFreq, warpFreq, 3, seed+2113) - 0.5) * (0.035 / float64(opts.Repeat))
	wu := tmsstWrap01(u + wx)
	wv := tmsstWrap01(v + wy)

	f1, f2, cellRand := tmsstVoronoi(wu, wv, px, py, 0.86, seed+2221)
	borderDist := f2 - f1

	// Stone rounding & irregular dry-stack gap profile.
	edgeJitter := (tmsstFBM(u, v, opts.Repeat*4, opts.Repeat*4, 3, seed+2339) - 0.5) * 0.045
	adjBorder := borderDist + edgeJitter

	gapMask := 1.0 - tmsstSmoothstep(0.025, 0.175, adjBorder)
	stoneMask := 1.0 - gapMask

	// Pillow dome from stone perimeter inward, modulated by per-stone protrusion.
	dome := tmsstSmoothstep(0.04, 0.34, adjBorder)
	dome = math.Pow(tmsstClamp01(dome), 0.62)

	stoneProtrude := (cellRand - 0.5) * 0.22
	facetNoise := tmsstFBM(u, v, opts.Repeat*3, opts.Repeat*4, 4, seed+2447)
	graniteSpeck := tmsstFBM(u, v, opts.Repeat*6, opts.Repeat*6, 3, seed+2551)

	stoneFaceH := 0.34 + dome*0.44 + stoneProtrude + (facetNoise-0.5)*0.12 + (graniteSpeck-0.5)*0.055 - f1*0.08
	soilGapH := 0.08 + (graniteSpeck-0.5)*0.05
	stoneH := tmsstLerp(soilGapH, stoneFaceH, stoneMask)

	// Per-stone mineral variation plus lighter weathered crowns.
	stoneCol := tmsstMixRGB(pal.stoneDark, pal.stoneBase, 0.25+0.75*cellRand)
	stoneCol = tmsstMixRGB(stoneCol, pal.stoneLight, tmsstSmoothstep(0.48, 0.90, dome*0.7+facetNoise*0.4)*0.48)
	stoneCol = tmsstMixRGB(stoneCol, pal.stoneDark, (1.0-graniteSpeck)*0.16)
	albedo := tmsstMixRGB(pal.mortar, stoneCol, stoneMask)

	rough := tmsstLerp(0.93, 0.72+(1.0-graniteSpeck)*0.16, stoneMask)
	cavity := tmsstClamp01(gapMask*0.95 + (1.0-dome)*0.25)

	// Crustose lichen colonies on exposed fieldstone faces.
	lichenMacro := tmsstFBM(u, v, opts.Repeat*2, opts.Repeat*2, 4, seed+2663)
	lf1, lf2, lRand := tmsstVoronoi(u, v, opts.Repeat*2, opts.Repeat*2, 0.90, seed+2777)
	lichenSpot := (1.0 - tmsstSmoothstep(0.18, 0.44, lf1+(lichenMacro-0.5)*0.22)) * (0.45 + 0.55*lRand)
	lichenRing := tmsstSmoothstep(0.02, 0.14, lf2-lf1)
	lichenField := lichenSpot*0.70 + lichenMacro*0.45
	lichenMask := tmsstOvergrowthMask(lichenField, opts.Wear*1.05) * stoneMask * (0.65 + 0.35*lichenRing)

	// Woodland moss nestled in dry-stack crevices and stone ledges.
	mossMacro := tmsstFBM(u, v, opts.Repeat*2, opts.Repeat*2, 4, seed+2887)
	mossTuft := tmsstFBM(u, v, opts.Repeat*6, opts.Repeat*6, 3, seed+2999)
	mossField := gapMask*0.78 + (1.0-dome)*0.30 + mossMacro*0.44 + (mossTuft-0.5)*0.16
	mossMask := tmsstOvergrowthMask(mossField, opts.Wear*0.95)

	lichenCol := tmsstMixRGB(pal.lichen, pal.mossTip, 0.18*lRand)
	mossCol := tmsstMixRGB(pal.mossDeep, pal.mossLush, tmsstSmoothstep(0.22, 0.76, mossMacro))
	mossCol = tmsstMixRGB(mossCol, pal.mossTip, tmsstSmoothstep(0.55, 0.90, mossTuft)*0.50)

	albedo = tmsstMixRGB(albedo, lichenCol, lichenMask*0.76)
	albedo = tmsstMixRGB(albedo, mossCol, mossMask*0.90)

	mossH := math.Max(stoneH, soilGapH+0.16) + (mossTuft-0.35)*0.10 + mossMask*0.06
	h := tmsstLerp(stoneH, mossH, mossMask*0.80) + lichenMask*0.022

	rough = tmsstLerp(rough, 0.86+graniteSpeck*0.08, lichenMask*0.85)
	rough = tmsstLerp(rough, 0.89+mossTuft*0.08, mossMask)
	cavity = tmsstClamp01(cavity*(1.0-mossMask*0.25) + mossMask*(1.0-mossTuft)*0.18)

	return tmsstSample{
		albedo:    albedo,
		height:    tmsstClamp01(h),
		roughness: tmsstClamp01(rough),
		cavity:    cavity,
	}
}

// tmsstEvalDungeon synthesizes damp dungeon cobble masonry with worn glossy
// cobble crowns, wet dark seepage seams, capillary damp halos, and thick
// velvet moss cushions tucked into the joints.
func tmsstEvalDungeon(u, v float64, opts tmsstOptions, pal tmsstPalette, seed uint64) tmsstSample {
	px := opts.Repeat * 2
	py := opts.Repeat * 2

	warpFreq := opts.Repeat * 3
	wx := (tmsstFBM(u, v, warpFreq, warpFreq, 3, seed+3109) - 0.5) * (0.030 / float64(opts.Repeat))
	wy := (tmsstFBM(u, v, warpFreq, warpFreq, 3, seed+3217) - 0.5) * (0.030 / float64(opts.Repeat))
	wu := tmsstWrap01(u + wx)
	wv := tmsstWrap01(v + wy)

	// Tightly laid rounded cobbles with moderate jitter.
	f1, f2, cellRand := tmsstVoronoi(wu, wv, px, py, 0.62, seed+3323)
	seamDist := f2 - f1

	cobbleMask := tmsstSmoothstep(0.045, 0.165, seamDist)
	seamMask := 1.0 - cobbleMask
	crown := tmsstSmoothstep(0.08, 0.42, seamDist)
	crown = math.Pow(tmsstClamp01(crown), 0.72)

	stoneGrain := tmsstFBM(u, v, opts.Repeat*5, opts.Repeat*5, 4, seed+3433)
	microPit := tmsstFBM(u, v, opts.Repeat*7, opts.Repeat*7, 3, seed+3541)
	dampField := tmsstFBM(u, v, opts.Repeat*2, opts.Repeat*2, 4, seed+3659)

	cobbleH := 0.36 + crown*0.44 + (cellRand-0.5)*0.14 + (stoneGrain-0.5)*0.07 + (microPit-0.5)*0.035
	wetSeamH := 0.12 + (microPit-0.5)*0.03
	stoneH := tmsstLerp(wetSeamH, cobbleH, cobbleMask)

	// Capillary dampness: seams and lower shoulders are darker and glossier.
	dampHalo := tmsstClamp01(seamMask*0.92 + (1.0-crown)*0.48 + tmsstSmoothstep(0.45, 0.85, dampField)*(0.35+0.35*opts.Wear))

	stoneCol := tmsstMixRGB(pal.stoneDark, pal.stoneBase, 0.25+0.60*cellRand)
	stoneCol = tmsstMixRGB(stoneCol, pal.stoneLight, crown*0.26*tmsstSmoothstep(0.45, 0.85, stoneGrain))
	// Wetness darkens porous stone substantially.
	albedo := tmsstMixRGB(stoneCol, pal.damp, dampHalo*0.64)
	albedo = tmsstMixRGB(pal.damp, albedo, cobbleMask)

	// Wet seams and slick damp cobbles have distinctly lower roughness (glossy moisture film).
	dryRough := 0.56 + (1.0-stoneGrain)*0.16 + (1.0-microPit)*0.08
	wetRough := 0.18 + microPit*0.10
	rough := tmsstLerp(dryRough, wetRough, dampHalo*0.82)
	cavity := tmsstClamp01(seamMask*0.88 + (1.0-crown)*0.22)

	// Velvet moss cushions thrive in the damp joints and creep onto cobble shoulders.
	mossMacro := tmsstFBM(u, v, opts.Repeat*2, opts.Repeat*2, 4, seed+3767)
	velvetTex := tmsstFBM(u, v, opts.Repeat*7, opts.Repeat*7, 3, seed+3877)
	mossField := seamMask*0.72 + (1.0-crown)*0.34 + mossMacro*0.44 + dampField*0.22 + (velvetTex-0.5)*0.14
	mossMask := tmsstOvergrowthMask(mossField, opts.Wear)

	mossCol := tmsstMixRGB(pal.mossDeep, pal.mossLush, tmsstSmoothstep(0.28, 0.82, mossMacro)*0.82)
	mossCol = tmsstMixRGB(mossCol, pal.mossTip, tmsstSmoothstep(0.62, 0.95, velvetTex)*0.36)
	// Damp velvet moss stays rich and dark-emerald.
	mossCol = tmsstMixRGB(mossCol, pal.mossDeep, dampHalo*0.25)

	albedo = tmsstMixRGB(albedo, mossCol, mossMask*0.92)

	mossH := math.Max(stoneH, wetSeamH+0.20) + (velvetTex-0.4)*0.08 + mossMask*0.075
	h := tmsstLerp(stoneH, mossH, mossMask*0.82)

	// Velvet moss is matte even when adjacent stone seams are wet and glossy.
	rough = tmsstLerp(rough, 0.85+velvetTex*0.10, mossMask)
	cavity = tmsstClamp01(cavity*(1.0-mossMask*0.28) + mossMask*(1.0-velvetTex)*0.20)

	return tmsstSample{
		albedo:    albedo,
		height:    tmsstClamp01(h),
		roughness: tmsstClamp01(rough),
		cavity:    cavity,
	}
}

func tmsstOvergrowthMask(field, wear float64) float64 {
	if wear <= 0.001 {
		return 0
	}
	threshold := tmsstLerp(0.98, 0.24, wear)
	return tmsstSmoothstep(threshold-0.13, threshold+0.13, field) * tmsstClamp01(0.32+0.68*wear)
}

func tmsstVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2, cellRand float64) {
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
			jx := 0.5 + (tmsstHash2(uint64(cx), uint64(cy), seed^0x1111)-0.5)*jitter
			jy := 0.5 + (tmsstHash2(uint64(cx), uint64(cy), seed^0x2222)-0.5)*jitter
			rx := float64(dx) + jx - fx
			ry := float64(dy) + jy - fy
			d := math.Hypot(rx, ry)
			if d < f1 {
				f2 = f1
				f1 = d
				cellRand = tmsstHash2(uint64(cx), uint64(cy), seed^0x3333)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellRand
}

func tmsstFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * tmsstPeriodicNoise(u, v, px, py, seed+uint64(i)*0x9e3779b9)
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

func tmsstPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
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

	n00 := tmsstHash2(uint64(x0), uint64(y0), seed)
	n10 := tmsstHash2(uint64(x1), uint64(y0), seed)
	n01 := tmsstHash2(uint64(x0), uint64(y1), seed)
	n11 := tmsstHash2(uint64(x1), uint64(y1), seed)

	nx0 := tmsstLerp(n00, n10, sx)
	nx1 := tmsstLerp(n01, n11, sx)
	return tmsstLerp(nx0, nx1, sy)
}

func tmsstHash2(x, y, seed uint64) float64 {
	h := x*0x9e3779b185ebca87 ^ y*0xc2b2ae3d27d4eb4f ^ seed*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tmsstWrap01(x float64) float64 {
	x -= math.Floor(x)
	if x < 0 {
		x += 1.0
	}
	if x >= 1.0 {
		x -= 1.0
	}
	return x
}

func tmsstMixRGB(a, b tmsstRGB, t float64) tmsstRGB {
	t = tmsstClamp01(t)
	return tmsstRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tmsstLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tmsstClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tmsstSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tmsstClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tmsstToByte(v float64) uint8 {
	v = tmsstClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tmsstMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
