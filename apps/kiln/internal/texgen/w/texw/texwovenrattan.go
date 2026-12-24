package texw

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
	twvrtDefaultSize   = 512
	twvrtMinSize       = 16
	twvrtMaxSize       = 4096
	twvrtDefaultRepeat = 4
	twvrtMinRepeat     = 1
	twvrtMaxRepeat     = 16
	twvrtDefaultStyle  = "cane"
	twvrtDefaultTint   = "natural"
	twvrtDefaultWear   = 0.25
	twvrtDefaultSeed   = int64(42)
)

var twvrtStyles = []string{"cane", "wicker", "tropical"}
var twvrtTints = []string{"natural", "honey", "bleached", "espresso", "weathered"}

var TexwovenrattanCommand = &clikit.Command{
	Name:    "texwovenrattan",
	Summary: "Synthesize seamless procedural woven rattan, open-hex Viennese chair cane, interlaced wicker, and tropical palm-reed PBR textures",
	Define:  twvrtDefine,
}

type twvrtRGB struct {
	r, g, b float64
}

type twvrtPalette struct {
	base  twvrtRGB
	light twvrtRGB
	dark  twvrtRGB
	void  twvrtRGB
	fray  twvrtRGB
}

type twvrtOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type twvrtOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type twvrtResult struct {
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

type twvrtMaps struct {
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

type twvrtSample struct {
	albedo    twvrtRGB
	height    float64
	roughness float64
	cavity    float64
}

type twvrtStrandHit struct {
	mask       float64
	height     float64
	profile    float64
	edgeDist   float64
	along      float64
	across     float64
	stripIndex int
	layerID    int
}

func twvrtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", twvrtDefaultStyle, "woven rattan basketry `style` ("+strings.Join(twvrtStyles, ", ")+")")
	size := clikit.SizeVar(fs, twvrtDefaultSize, twvrtMinSize, twvrtMaxSize)
	fs.IntVar(&repeat, "repeat", twvrtDefaultRepeat, fmt.Sprintf("weave pattern `repeats` per edge (%d..%d)", twvrtMinRepeat, twvrtMaxRepeat))
	fs.StringVar(&tint, "tint", twvrtDefaultTint, "rattan and cane finish `tint` ("+strings.Join(twvrtTints, ", ")+")")
	fs.Float64Var(&wear, "wear", twvrtDefaultWear, "fiber fraying, sun-bleach scuffing, and crevice patina `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", twvrtDefaultSeed, "deterministic integer `seed` for strand and fiber variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex wovenrattan takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex wovenrattan requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !twvrtIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(twvrtStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !twvrtIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(twvrtTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < twvrtMinRepeat || repeat > twvrtMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", twvrtMinRepeat, twvrtMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := twvrtOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := twvrtSynthesize(opts)
		paths := twvrtResolvePaths(outPrefix)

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
			if err := twvrtWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := twvrtResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texwovenrattan"},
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

func twvrtIsValidStyle(s string) bool {
	for _, v := range twvrtStyles {
		if s == v {
			return true
		}
	}
	return false
}

func twvrtIsValidTint(t string) bool {
	for _, v := range twvrtTints {
		if t == v {
			return true
		}
	}
	return false
}

func twvrtLookupPalette(tint string) twvrtPalette {
	switch tint {
	case "honey":
		return twvrtPalette{
			base:  twvrtRGB{0.66, 0.44, 0.20},
			light: twvrtRGB{0.81, 0.59, 0.31},
			dark:  twvrtRGB{0.35, 0.20, 0.08},
			void:  twvrtRGB{0.07, 0.04, 0.02},
			fray:  twvrtRGB{0.78, 0.60, 0.37},
		}
	case "bleached":
		return twvrtPalette{
			base:  twvrtRGB{0.80, 0.75, 0.64},
			light: twvrtRGB{0.90, 0.86, 0.77},
			dark:  twvrtRGB{0.52, 0.47, 0.38},
			void:  twvrtRGB{0.12, 0.11, 0.09},
			fray:  twvrtRGB{0.91, 0.88, 0.81},
		}
	case "espresso":
		return twvrtPalette{
			base:  twvrtRGB{0.27, 0.18, 0.12},
			light: twvrtRGB{0.40, 0.28, 0.19},
			dark:  twvrtRGB{0.13, 0.08, 0.05},
			void:  twvrtRGB{0.03, 0.02, 0.015},
			fray:  twvrtRGB{0.47, 0.35, 0.24},
		}
	case "weathered":
		return twvrtPalette{
			base:  twvrtRGB{0.55, 0.51, 0.45},
			light: twvrtRGB{0.69, 0.65, 0.58},
			dark:  twvrtRGB{0.31, 0.28, 0.24},
			void:  twvrtRGB{0.08, 0.075, 0.065},
			fray:  twvrtRGB{0.74, 0.71, 0.65},
		}
	default: // natural
		return twvrtPalette{
			base:  twvrtRGB{0.72, 0.58, 0.37},
			light: twvrtRGB{0.84, 0.72, 0.50},
			dark:  twvrtRGB{0.41, 0.30, 0.17},
			void:  twvrtRGB{0.08, 0.06, 0.035},
			fray:  twvrtRGB{0.83, 0.75, 0.58},
		}
	}
}

func twvrtResolvePaths(outPrefix string) twvrtOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return twvrtOutputPaths{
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
	return twvrtOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func twvrtWritePNG(path string, img *image.NRGBA) error {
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

func twvrtSynthesize(opts twvrtOptions) twvrtMaps {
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

	pal := twvrtLookupPalette(opts.Tint)
	seed := uint64(opts.Seed) ^ 0x517cc1b727220a95
	invW := 1.0 / float64(nw)
	invH := 1.0 / float64(nh)

	var sumLuma, sumRough float64

	for y := 0; y < nh; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < nw; x++ {
			u := (float64(x) + 0.5) * invW
			s := twvrtEvalSurface(u, v, opts, pal, seed)

			idx := y*nw + x
			heights[idx] = s.height
			cavities[idx] = s.cavity

			rC := twvrtClamp01(s.albedo.r)
			gC := twvrtClamp01(s.albedo.g)
			bC := twvrtClamp01(s.albedo.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: twvrtToByte(rC),
				G: twvrtToByte(gC),
				B: twvrtToByte(bC),
				A: 255,
			})

			h8 := twvrtToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			ro := twvrtClamp01(s.roughness)
			ro8 := twvrtToByte(ro)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ro8, G: ro8, B: ro8, A: 255})

			luma := 0.2126*rC + 0.7152*gC + 0.0722*bC
			albedoLuma[idx] = luma
			sumLuma += luma
			sumRough += ro
		}
	}

	normalStrength := 3.8
	aoStrength := 1.55
	switch opts.Style {
	case "wicker":
		normalStrength = 4.2
		aoStrength = 1.40
	case "tropical":
		normalStrength = 3.5
		aoStrength = 1.35
	}

	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	gradScaleX := max(normalStrength*(float64(nw)/256.0), 1.1)
	gradScaleY := max(normalStrength*(float64(nh)/256.0), 1.1)

	aoR1 := twvrtMaxInt(1, min(nw, nh)/64)
	aoR2 := twvrtMaxInt(2, min(nw, nh)/24)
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
				R: twvrtToByte(nx*0.5 + 0.5),
				G: twvrtToByte(ny*0.5 + 0.5),
				B: twvrtToByte(nz*0.5 + 0.5),
				A: 255,
			})

			occ := twvrtSampleAO(heights, nw, nh, x, y, hC, aoR1)*0.6 +
				twvrtSampleAO(heights, nw, nh, x, y, hC, aoR2)*0.4
			aoVal := twvrtClamp01(1.0 - occ*aoStrength - cavities[idx]*0.62)
			ao8 := twvrtToByte(aoVal)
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
	return twvrtMaps{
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

func twvrtSampleAO(heights []float64, w, h, x, y int, centerH float64, r int) float64 {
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

func twvrtEvalSurface(u, v float64, opts twvrtOptions, pal twvrtPalette, seed uint64) twvrtSample {
	switch opts.Style {
	case "wicker":
		return twvrtEvalWicker(u, v, opts, pal, seed)
	case "tropical":
		return twvrtEvalTropical(u, v, opts, pal, seed)
	default:
		return twvrtEvalCane(u, v, opts, pal, seed)
	}
}

// twvrtEvalCane models classic open-hex Viennese chair cane webbing: paired
// orthogonal rattan strips interlaced with +45 and -45 degree diagonal cane
// strands leaving deep open octagonal/hexagonal voids between rosettes.
func twvrtEvalCane(u, v float64, opts twvrtOptions, pal twvrtPalette, seed uint64) twvrtSample {
	rep := opts.Repeat
	gu := u * float64(rep)
	gv := v * float64(rep)

	iu := twvrtModInt(int(math.Floor(gu)), rep)
	iv := twvrtModInt(int(math.Floor(gv)), rep)
	fu := gu - math.Floor(gu)
	fv := gv - math.Floor(gv)

	// Subtle organic hand-woven wobble, strictly periodic.
	wobbleU := (twvrtFBM(u, v, rep*2, rep*2, 2, seed+101) - 0.5) * 0.016
	wobbleV := (twvrtFBM(u, v, rep*2, rep*2, 2, seed+211) - 0.5) * 0.016
	fuW := twvrtFrac(fu + wobbleU)
	fvW := twvrtFrac(fv + wobbleV)

	const halfW = 0.056
	const diagHalfW = 0.052

	var hits [4]twvrtStrandHit

	// 1. Vertical paired strands at fu = 0.22 and fu = 0.78.
	dV0 := twvrtWrapSigned(fuW, 0.22)
	dV1 := twvrtWrapSigned(fuW, 0.78)
	vSub := 0
	dV := dV0
	if math.Abs(dV1) < math.Abs(dV0) {
		dV = dV1
		vSub = 1
	}
	if math.Abs(dV) < halfW {
		t := dV / halfW
		prof := math.Sqrt(math.Max(0, 1.0-t*t))
		// Undulate over/under horizontal strands.
		wave := math.Cos(2.0 * math.Pi * (fv - 0.22 + 0.5*float64(vSub)))
		h := 0.38 + 0.20*prof + 0.11*wave
		hits[0] = twvrtStrandHit{
			mask:       1.0 - twvrtSmoothstep(0.84, 1.0, math.Abs(t)),
			height:     h,
			profile:    prof,
			edgeDist:   1.0 - math.Abs(t),
			along:      gv,
			across:     t,
			stripIndex: twvrtModInt(iu*2+vSub, rep*2),
			layerID:    0,
		}
	}

	// 2. Horizontal paired strands at fv = 0.22 and fv = 0.78.
	dH0 := twvrtWrapSigned(fvW, 0.22)
	dH1 := twvrtWrapSigned(fvW, 0.78)
	hSub := 0
	dH := dH0
	if math.Abs(dH1) < math.Abs(dH0) {
		dH = dH1
		hSub = 1
	}
	if math.Abs(dH) < halfW {
		t := dH / halfW
		prof := math.Sqrt(math.Max(0, 1.0-t*t))
		wave := -math.Cos(2.0 * math.Pi * (fu - 0.22 + 0.5*float64(hSub)))
		h := 0.39 + 0.20*prof + 0.11*wave
		hits[1] = twvrtStrandHit{
			mask:       1.0 - twvrtSmoothstep(0.84, 1.0, math.Abs(t)),
			height:     h,
			profile:    prof,
			edgeDist:   1.0 - math.Abs(t),
			along:      gu,
			across:     t,
			stripIndex: twvrtModInt(iv*2+hSub, rep*2),
			layerID:    1,
		}
	}

	// 3. +45 degree diagonal strand along fu - fv == 0 (mod 1).
	invSqrt2 := 1.0 / math.Sqrt2
	dP := twvrtWrapSigned(twvrtFrac(fuW-fvW), 0.0) * invSqrt2
	if math.Abs(dP) < diagHalfW {
		t := dP / diagHalfW
		prof := math.Sqrt(math.Max(0, 1.0-t*t))
		wave := math.Cos(2.0 * math.Pi * (fu + fv))
		h := 0.50 + 0.22*prof + 0.13*wave
		idxP := twvrtModInt(int(math.Floor(gu-gv+0.5)), rep)
		hits[2] = twvrtStrandHit{
			mask:       1.0 - twvrtSmoothstep(0.84, 1.0, math.Abs(t)),
			height:     h,
			profile:    prof,
			edgeDist:   1.0 - math.Abs(t),
			along:      (gu + gv) * invSqrt2,
			across:     t,
			stripIndex: idxP,
			layerID:    2,
		}
	}

	// 4. -45 degree diagonal strand along fu + fv == 0 (mod 1).
	dM := twvrtWrapSigned(twvrtFrac(fuW+fvW), 0.0) * invSqrt2
	if math.Abs(dM) < diagHalfW {
		t := dM / diagHalfW
		prof := math.Sqrt(math.Max(0, 1.0-t*t))
		wave := -math.Cos(2.0 * math.Pi * (fu - fv))
		h := 0.52 + 0.22*prof + 0.13*wave
		idxM := twvrtModInt(int(math.Floor(gu+gv+0.5)), rep)
		hits[3] = twvrtStrandHit{
			mask:       1.0 - twvrtSmoothstep(0.84, 1.0, math.Abs(t)),
			height:     h,
			profile:    prof,
			edgeDist:   1.0 - math.Abs(t),
			along:      (gu - gv) * invSqrt2,
			across:     t,
			stripIndex: idxM,
			layerID:    3,
		}
	}

	// Select highest visible strand and second-highest for crossing occlusion.
	bestIdx := -1
	bestH := -1.0
	secondH := -1.0
	for i := range hits {
		if hits[i].mask <= 0.001 {
			continue
		}
		if hits[i].height > bestH {
			secondH = bestH
			bestH = hits[i].height
			bestIdx = i
		} else if hits[i].height > secondH {
			secondH = hits[i].height
		}
	}

	macroVar := twvrtFBM(u, v, rep*2, rep*2, 3, seed+307)
	wearNoise := twvrtFBM(u, v, rep*4, rep*4, 4, seed+409)

	// Open hexagonal/octagonal void between cane strands.
	if bestIdx < 0 {
		voidH := 0.03 + 0.02*macroVar
		voidCol := twvrtMixRGB(pal.void, pal.dark, 0.12*macroVar)
		return twvrtSample{
			albedo:    voidCol,
			height:    voidH,
			roughness: 0.92,
			cavity:    0.96,
		}
	}

	hit := hits[bestIdx]
	stripRand := twvrtHash2(uint64(hit.stripIndex+1), uint64(hit.layerID+7), seed+503)

	// Longitudinal vascular fiber striations along the cane strip.
	fiberFreq := rep * 6
	fiber1 := twvrtPeriodicNoise(u, v, fiberFreq, fiberFreq, seed+601+uint64(hit.layerID)*31)
	striation := 0.5 + 0.5*math.Sin((hit.across*16.0+stripRand*6.2831853)+(fiber1-0.5)*1.4)
	fineGrain := twvrtFBM(u, v, rep*8, rep*8, 3, seed+701)

	// Crossing shadow when another strand passes right underneath.
	crossOcc := 0.0
	if secondH > 0 {
		gap := bestH - secondH
		crossOcc = 1.0 - twvrtSmoothstep(0.02, 0.24, gap)
	}
	edgeRim := 1.0 - twvrtSmoothstep(0.0, 0.28, hit.edgeDist)

	col := twvrtMixRGB(pal.dark, pal.base, 0.55+0.35*hit.profile)
	col = twvrtMixRGB(col, pal.light, (stripRand*0.42+striation*0.26)*hit.profile)
	col = twvrtMixRGB(col, pal.dark, edgeRim*0.32+crossOcc*0.26+(1.0-fineGrain)*0.08)

	// Wear: frayed edges, sun-bleached scuffs, darkened dust in crossings.
	frayField := edgeRim*0.55 + wearNoise*0.55 + (1.0-striation)*0.20
	frayMask := twvrtWearMask(frayField, opts.Wear)
	dustMask := twvrtWearMask(crossOcc*0.75+(1.0-wearNoise)*0.40, opts.Wear*0.85)
	col = twvrtMixRGB(col, pal.fray, frayMask*0.62)
	col = twvrtMixRGB(col, pal.dark, dustMask*0.45)

	// Natural rattan cane has a semi-gloss silica rind on the crown and rougher cut edges.
	rough := 0.36 + (1.0-hit.profile)*0.22 + edgeRim*0.18 + (1.0-striation)*0.07 + frayMask*0.30 + dustMask*0.14
	rough = twvrtClamp01(rough)

	// Soft blend at the very perimeter of the strand into the void.
	height := twvrtLerp(0.04, twvrtClamp01(hit.height+(striation-0.5)*0.025-frayMask*0.04), hit.mask)
	col = twvrtMixRGB(pal.void, col, hit.mask)
	cavity := twvrtLerp(0.94, twvrtClamp01(edgeRim*0.48+crossOcc*0.52+dustMask*0.20), hit.mask)
	rough = twvrtLerp(0.92, rough, hit.mask)

	return twvrtSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// twvrtEvalWicker models tight interlaced wicker furniture basketweave: bundled
// horizontal rattan weft reeds undulating tightly over and under cylindrical
// vertical warp stakes.
func twvrtEvalWicker(u, v float64, opts twvrtOptions, pal twvrtPalette, seed uint64) twvrtSample {
	cols := opts.Repeat * 2
	rows := opts.Repeat * 4

	wobbleU := (twvrtFBM(u, v, cols, rows, 2, seed+109) - 0.5) * 0.035
	wobbleV := (twvrtFBM(u, v, cols, rows, 2, seed+223) - 0.5) * 0.035

	gx := (u + wobbleU/float64(cols)) * float64(cols)
	gy := (v + wobbleV/float64(rows)) * float64(rows)

	ix := twvrtModInt(int(math.Floor(gx)), cols)
	iy := twvrtModInt(int(math.Floor(gy)), rows)
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	// Horizontal paired weft reeds (2 bundled cylindrical reeds per row).
	reedIdx := 0
	localY := (fy - 0.25) / 0.24
	if fy >= 0.5 {
		reedIdx = 1
		localY = (fy - 0.75) / 0.24
	}
	absLY := math.Abs(localY)
	weftProf := 0.0
	if absLY < 1.0 {
		weftProf = math.Sqrt(math.Max(0, 1.0-absLY*absLY))
	}

	// Periodic sinusoidal arch over/under vertical warp stakes.
	// cols is even, so pi*(gx + iy%2) is strictly periodic in u and v.
	phase := math.Pi * (gx + float64(iy%2))
	arch := math.Cos(phase)
	weftH := 0.36 + 0.30*weftProf + 0.22*arch
	if absLY >= 1.0 {
		weftH = 0.08
	}

	// Vertical warp stake centered at fx = 0.5 in each column.
	localX := (fx - 0.5) / 0.34
	absLX := math.Abs(localX)
	warpProf := 0.0
	if absLX < 1.0 {
		warpProf = math.Sqrt(math.Max(0, 1.0-absLX*absLX))
	}
	warpH := 0.38 + 0.27*warpProf - 0.14*arch
	if absLX >= 1.0 {
		warpH = 0.06
	}

	// Determine whether weft or warp is on top and compute contact pinch.
	useWeft := weftH >= warpH
	topH := warpH
	botH := weftH
	if useWeft {
		topH = weftH
		botH = warpH
	}
	pinch := 1.0 - twvrtSmoothstep(0.0, 0.16, topH-botH)

	// Inter-reed groove between the two bundled weft reeds and between rows.
	reedGroove := twvrtSmoothstep(0.72, 1.0, absLY)
	warpEdge := twvrtSmoothstep(0.74, 1.0, absLX)

	fineNoise := twvrtFBM(u, v, cols*4, rows*4, 3, seed+317)
	wearNoise := twvrtFBM(u, v, cols*2, rows*2, 4, seed+419)

	var stripRand, striation, prof, edgeFactor float64
	if useWeft {
		stripRand = twvrtHash2(uint64(iy*2+reedIdx+1), 17, seed+521)
		striation = 0.5 + 0.5*math.Sin(localY*14.0+stripRand*6.2831853+(fineNoise-0.5)*1.8)
		prof = weftProf
		edgeFactor = reedGroove
	} else {
		stripRand = twvrtHash2(uint64(ix+1), 29, seed+613)
		striation = 0.5 + 0.5*math.Sin(localX*14.0+stripRand*6.2831853+(fineNoise-0.5)*1.8)
		prof = warpProf
		edgeFactor = warpEdge
	}

	// Subtle bamboo/rattan growth nodes along the reeds.
	nodeWave := 0.0
	if useWeft {
		nodePos := twvrtFrac(gx*0.5 + stripRand)
		nodeWave = 1.0 - twvrtSmoothstep(0.0, 0.045, math.Abs(nodePos-0.5))
	} else {
		nodePos := twvrtFrac(gy*0.25 + stripRand)
		nodeWave = 1.0 - twvrtSmoothstep(0.0, 0.045, math.Abs(nodePos-0.5))
	}

	// Deep gap between reeds where neither reed nor warp covers.
	solidMask := 1.0
	if !useWeft && absLX >= 0.98 && absLY >= 0.98 {
		solidMask = 0.0
	} else if useWeft {
		solidMask = 1.0 - twvrtSmoothstep(0.90, 1.0, absLY)
	} else {
		solidMask = 1.0 - twvrtSmoothstep(0.90, 1.0, absLX)
	}

	col := twvrtMixRGB(pal.dark, pal.base, 0.42+0.48*prof)
	col = twvrtMixRGB(col, pal.light, (stripRand*0.38+striation*0.24)*prof)
	col = twvrtMixRGB(col, pal.dark, pinch*0.42+edgeFactor*0.30+nodeWave*0.22)

	// Wear: crown scuffing/fraying + darkened grime in weave pockets.
	frayField := prof*0.45 + wearNoise*0.55 + edgeFactor*0.25
	frayMask := twvrtWearMask(frayField, opts.Wear)
	grimeMask := twvrtWearMask(pinch*0.65+edgeFactor*0.45+(1.0-wearNoise)*0.30, opts.Wear)
	col = twvrtMixRGB(col, pal.fray, frayMask*0.52)
	col = twvrtMixRGB(col, pal.dark, grimeMask*0.42)

	rough := 0.44 + (1.0-prof)*0.22 + edgeFactor*0.16 + pinch*0.14 + (1.0-striation)*0.07 + frayMask*0.26 + grimeMask*0.12
	rough = twvrtClamp01(rough)

	height := twvrtClamp01(topH + (striation-0.5)*0.022 + nodeWave*0.025 - edgeFactor*0.08 - frayMask*0.03)
	cavity := twvrtClamp01(pinch*0.55 + edgeFactor*0.48 + grimeMask*0.18)

	// Dark crevice fallback for tiny pinholes between orthogonal cylinders.
	col = twvrtMixRGB(pal.void, col, solidMask)
	height = twvrtLerp(0.06, height, solidMask)
	rough = twvrtLerp(0.90, rough, solidMask)
	cavity = twvrtLerp(0.90, cavity, solidMask)

	return twvrtSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// twvrtEvalTropical models rustic tropical palm-reed wall matting: wide, coarse
// dried palm-leaf strips plaited in a 2-over-2 diagonal twill weave with rough
// fibrous veins, uneven organic strip edges, and sun-dried wear.
func twvrtEvalTropical(u, v float64, opts twvrtOptions, pal twvrtPalette, seed uint64) twvrtSample {
	// k is a multiple of 4 so (u+v)*k and (u-v)*k shift by multiples of 4 under
	// u -> u+1 and v -> v+1, guaranteeing exact 2-over-2 twill periodicity.
	k := opts.Repeat * 4
	fk := float64(k)

	// Slight rustic organic warp, strictly periodic.
	warpP := (twvrtFBM(u, v, k/2, k/2, 2, seed+131) - 0.5) * 0.10
	warpQ := (twvrtFBM(u, v, k/2, k/2, 2, seed+241) - 0.5) * 0.10

	p := (u+v)*fk + warpP
	q := (u-v)*fk + warpQ

	ip := twvrtModInt(int(math.Floor(p)), k)
	iq := twvrtModInt(int(math.Floor(q)), k)
	fp := p - math.Floor(p)
	fq := q - math.Floor(q)

	// 2-over-2 twill phase: determines whether P-strip or Q-strip is on top.
	twillPhase := twvrtModInt(ip+iq, 4)
	pOnTop := twillPhase < 2

	// Cross-strip crowned profiles (wider, flatter dried palm leaves than cane).
	lp := (fp - 0.5) * 2.0
	lq := (fq - 0.5) * 2.0
	absLP := math.Abs(lp)
	absLQ := math.Abs(lq)

	profP := math.Pow(math.Max(0, 1.0-absLP*absLP), 0.38)
	profQ := math.Pow(math.Max(0, 1.0-absLQ*absLQ), 0.38)

	// Smooth weave arch along the strip length across 4-cell twill period.
	// Using continuous coordinates p and q ensures smooth transitions with zero steps.
	archP := math.Sin(math.Pi * 0.5 * (p + q))
	archQ := -archP

	// Gap between neighboring strips of the same direction.
	gapP := twvrtSmoothstep(0.84, 1.0, absLP)
	gapQ := twvrtSmoothstep(0.84, 1.0, absLQ)

	var stripRand, across, prof, edgeGap, tuckShadow float64
	var height float64
	if pOnTop {
		stripRand = twvrtHash2(uint64(ip+1), 41, seed+353)
		across = lp
		prof = profP
		edgeGap = gapP
		// Tuck shadow where P-strip dives under Q-strip at twill transition edges.
		if twillPhase == 0 {
			tuckShadow = 1.0 - twvrtSmoothstep(0.0, 0.28, fq)
		} else {
			tuckShadow = 1.0 - twvrtSmoothstep(0.0, 0.28, 1.0-fq)
		}
		height = 0.44 + 0.24*profP + 0.14*math.Max(0, archP) - 0.14*tuckShadow - 0.16*gapP
	} else {
		stripRand = twvrtHash2(uint64(iq+1), 59, seed+467)
		across = lq
		prof = profQ
		edgeGap = gapQ
		if twillPhase == 2 {
			tuckShadow = 1.0 - twvrtSmoothstep(0.0, 0.28, fp)
		} else {
			tuckShadow = 1.0 - twvrtSmoothstep(0.0, 0.28, 1.0-fp)
		}
		height = 0.44 + 0.24*profQ + 0.14*math.Max(0, archQ) - 0.14*tuckShadow - 0.16*gapQ
	}

	// Coarse fibrous palm-leaf longitudinal veins and dry reed micro-texture.
	veinNoise := twvrtFBM(u, v, k*2, k*2, 3, seed+577)
	veins := 0.5 + 0.5*math.Sin(across*22.0+stripRand*6.2831853+(veinNoise-0.5)*2.2)
	macroVar := twvrtFBM(u, v, opts.Repeat*2, opts.Repeat*2, 3, seed+683)
	wearNoise := twvrtFBM(u, v, k, k, 4, seed+797)

	// Rustic palm-reed color has stronger per-strip tonal variation and dry matte look.
	col := twvrtMixRGB(pal.dark, pal.base, 0.36+0.46*prof+0.18*stripRand)
	col = twvrtMixRGB(col, pal.light, (veins*0.24+macroVar*0.22)*prof)
	col = twvrtMixRGB(col, pal.dark, tuckShadow*0.44+edgeGap*0.48+(1.0-veinNoise)*0.12)

	// Wear: frayed dry leaf splinters, sun-bleached patches, darkened weathering.
	frayField := edgeGap*0.50 + wearNoise*0.55 + (1.0-veins)*0.22
	frayMask := twvrtWearMask(frayField, opts.Wear)
	stainMask := twvrtWearMask(tuckShadow*0.60+(1.0-macroVar)*0.48, opts.Wear)
	col = twvrtMixRGB(col, pal.fray, frayMask*0.58)
	col = twvrtMixRGB(col, pal.dark, stainMask*0.38)

	// Dried tropical palm matting is noticeably rougher and more matte than varnished cane.
	rough := 0.62 + (1.0-prof)*0.16 + edgeGap*0.14 + (1.0-veins)*0.09 + frayMask*0.18 + stainMask*0.08
	rough = twvrtClamp01(rough)

	height = twvrtClamp01(height + (veins-0.5)*0.035 + (veinNoise-0.5)*0.025 - frayMask*0.04)
	cavity := twvrtClamp01(tuckShadow*0.56 + edgeGap*0.68 + stainMask*0.18)

	return twvrtSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

func twvrtWearMask(field, wear float64) float64 {
	if wear <= 0.001 {
		return 0
	}
	threshold := twvrtLerp(0.95, 0.26, wear)
	return twvrtSmoothstep(threshold-0.14, threshold+0.14, field) * twvrtClamp01(0.35+0.65*wear)
}

func twvrtFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * twvrtPeriodicNoise(u, v, px, py, seed+uint64(i)*0x9e3779b9)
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

func twvrtPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	x := u * float64(px)
	y := v * float64(py)
	x0 := twvrtModInt(int(math.Floor(x)), px)
	y0 := twvrtModInt(int(math.Floor(y)), py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := twvrtHash2(uint64(x0), uint64(y0), seed)
	n10 := twvrtHash2(uint64(x1), uint64(y0), seed)
	n01 := twvrtHash2(uint64(x0), uint64(y1), seed)
	n11 := twvrtHash2(uint64(x1), uint64(y1), seed)

	nx0 := twvrtLerp(n00, n10, sx)
	nx1 := twvrtLerp(n01, n11, sx)
	return twvrtLerp(nx0, nx1, sy)
}

func twvrtHash2(x, y, seed uint64) float64 {
	h := x*0x9e3779b185ebca87 ^ y*0xc2b2ae3d27d4eb4f ^ seed*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func twvrtWrapSigned(x, center float64) float64 {
	d := x - center
	d -= math.Round(d)
	return d
}

func twvrtFrac(x float64) float64 {
	return x - math.Floor(x)
}

func twvrtModInt(a, m int) int {
	if m <= 0 {
		return 0
	}
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func twvrtMixRGB(a, b twvrtRGB, t float64) twvrtRGB {
	t = twvrtClamp01(t)
	return twvrtRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func twvrtLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func twvrtClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func twvrtSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := twvrtClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func twvrtToByte(v float64) uint8 {
	v = twvrtClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func twvrtMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
