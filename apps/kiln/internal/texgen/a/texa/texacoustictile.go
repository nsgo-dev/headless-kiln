package texa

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
	tacstxDefaultSize   = 512
	tacstxMinSize       = 16
	tacstxMaxSize       = 4096
	tacstxDefaultRepeat = 4
	tacstxMinRepeat     = 1
	tacstxMaxRepeat     = 64
	tacstxDefaultWear   = 0.25
	tacstxMinWear       = 0.0
	tacstxMaxWear       = 1.0
	tacstxDefaultSeed   = int64(42)
)

var tacstxStyles = []string{"foam", "ceiling", "slat"}

var TexacoustictileCommand = &clikit.Command{
	Name:    "texacoustictile",
	Summary: "Synthesize seamless procedural studio acoustic foam, fissured mineral ceiling tile, and slatted oak acoustic panel PBR textures",
	Define:  tacstxDefine,
}

type tacstxResult struct {
	clikit.Result
	OutPrefix        string  `json:"outPrefix"`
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

type tacstxOptions struct {
	Size    int
	Style   string
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tacstxRGB
	Wear    float64
	Seed    int64
}

type tacstxMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.Gray
	AO               *image.Gray
	Height           *image.Gray
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	MeanHeight       float64
	SeamlessEdgeDiff float64
}

type tacstxRGB struct {
	r, g, b float64
}

type tacstxOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

func tacstxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		size      int
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output directory or file `prefix` for 5-map PBR PNG output (required)")
	fs.StringVar(&style, "style", "foam", "acoustic tile pattern `style` ("+strings.Join(tacstxStyles, ", ")+")")
	fs.IntVar(&size, "size", tacstxDefaultSize, fmt.Sprintf("square texture `resolution` in pixels (%d..%d)", tacstxMinSize, tacstxMaxSize))
	fs.IntVar(&repeat, "repeat", tacstxDefaultRepeat, fmt.Sprintf("periodic tile `repeats` per axis (%d..%d)", tacstxMinRepeat, tacstxMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex color override for the primary tile surface")
	fs.Float64Var(&wear, "wear", tacstxDefaultWear, fmt.Sprintf("surface dust, yellowing, scuffing, and edge wear `intensity` (%g..%g)", tacstxMinWear, tacstxMaxWear))
	fs.Int64Var(&seed, "seed", tacstxDefaultSeed, "deterministic integer `seed` for pores, fissures, wood grain, and wear")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex acoustictile takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex acoustictile requires -o <dir-or-prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tacstxIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tacstxStyles, ", "), style)
		}

		if size < tacstxMinSize || size > tacstxMaxSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", tacstxMinSize, tacstxMaxSize, size)
		}
		if repeat < tacstxMinRepeat || repeat > tacstxMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tacstxMinRepeat, tacstxMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tacstxMinWear || wear > tacstxMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tacstxMinWear, tacstxMaxWear, wear)
		}

		normTint := ""
		hasTint := false
		var tintRGB tacstxRGB
		if rawTint := strings.TrimSpace(tint); rawTint != "" {
			rgb, ok := tacstxParseHex(rawTint)
			if !ok {
				return clikit.Usagef("-tint must be a #RRGGBB hex color, got %q", tint)
			}
			normTint = fmt.Sprintf("#%02x%02x%02x", tacstxToByte(rgb.r), tacstxToByte(rgb.g), tacstxToByte(rgb.b))
			hasTint = true
			tintRGB = rgb
		}

		opts := tacstxOptions{
			Size:    size,
			Style:   style,
			Repeat:  repeat,
			Tint:    normTint,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tacstxSynthesize(opts)
		paths := tacstxResolvePaths(outPrefix)

		if err := tacstxWritePNG(paths.albedo, maps.Albedo); err != nil {
			return err
		}
		if err := tacstxWritePNG(paths.normal, maps.Normal); err != nil {
			return err
		}
		if err := tacstxWritePNG(paths.roughness, maps.Roughness); err != nil {
			return err
		}
		if err := tacstxWritePNG(paths.ao, maps.AO); err != nil {
			return err
		}
		if err := tacstxWritePNG(paths.height, maps.Height); err != nil {
			return err
		}

		doc := tacstxResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texacoustictile"},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Size:             opts.Size,
			Style:            opts.Style,
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			MeanAO:           maps.MeanAO,
			MeanHeight:       maps.MeanHeight,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if !asJSON {
			tintLabel := opts.Tint
			if tintLabel == "" {
				tintLabel = "default"
			}
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Size, opts.Size, opts.Style, opts.Repeat, tintLabel, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tacstxIsValidStyle(s string) bool {
	for _, v := range tacstxStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tacstxParseHex(s string) (tacstxRGB, bool) {
	hex := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "#")
	if len(hex) != 6 {
		return tacstxRGB{}, false
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return tacstxRGB{}, false
	}
	return tacstxRGB{
		r: float64((v>>16)&0xff) / 255.0,
		g: float64((v>>8)&0xff) / 255.0,
		b: float64(v&0xff) / 255.0,
	}, true
}

func tacstxResolvePaths(outPrefix string) tacstxOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tacstxOutputPaths{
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
	return tacstxOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tacstxSynthesize(opts tacstxOptions) tacstxMaps {
	n := opts.Size
	total := n * n

	if opts.Tint != "" && !opts.HasTint {
		if rgb, ok := tacstxParseHex(opts.Tint); ok {
			opts.HasTint = true
			opts.TintRGB = rgb
		}
	}

	heights := make([]float64, total)
	albedoBuf := make([]tacstxRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	switch opts.Style {
	case "ceiling":
		tacstxSynthesizeCeiling(opts, heights, albedoBuf, roughBuf, cavityBuf)
	case "slat":
		tacstxSynthesizeSlat(opts, heights, albedoBuf, roughBuf, cavityBuf)
	default:
		tacstxSynthesizeFoam(opts, heights, albedoBuf, roughBuf, cavityBuf)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	normalImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	roughImg := image.NewGray(image.Rect(0, 0, n, n))
	aoImg := image.NewGray(image.Rect(0, 0, n, n))
	heightImg := image.NewGray(image.Rect(0, 0, n, n))

	normalStrength := 4.4
	switch opts.Style {
	case "ceiling":
		normalStrength = 3.2
	case "slat":
		normalStrength = 4.0
	}
	gradScale := normalStrength * (float64(n) / 512.0)
	if gradScale < 0.90 {
		gradScale = 0.90
	}

	var sumLuma, sumRough, sumAO, sumHeight float64

	for y := 0; y < n; y++ {
		ym := (y - 1 + n) % n
		yp := (y + 1) % n
		for x := 0; x < n; x++ {
			xm := (x - 1 + n) % n
			xp := (x + 1) % n
			idx := y*n + x

			// Periodic 3x3 Sobel finite differences for strictly seamless tangent-space normals.
			hTL := heights[ym*n+xm]
			hT := heights[ym*n+x]
			hTR := heights[ym*n+xp]
			hL := heights[y*n+xm]
			hC := heights[idx]
			hR := heights[y*n+xp]
			hBL := heights[yp*n+xm]
			hB := heights[yp*n+x]
			hBR := heights[yp*n+xp]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScale
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScale

			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tacstxToByte(nx*0.5 + 0.5),
				G: tacstxToByte(ny*0.5 + 0.5),
				B: tacstxToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tacstxClamp01((localMean - hC) * 3.0)
			aoVal := tacstxClamp01(1.0 - cavityBuf[idx]*0.68 - crevice*0.22)
			aoImg.SetGray(x, y, color.Gray{Y: tacstxToByte(aoVal)})
			sumAO += aoVal

			hVal := tacstxClamp01(hC)
			heightImg.SetGray(x, y, color.Gray{Y: tacstxToByte(hVal)})
			sumHeight += hVal

			rVal := tacstxClamp01(roughBuf[idx])
			roughImg.SetGray(x, y, color.Gray{Y: tacstxToByte(rVal)})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tacstxClamp01(c.r)
			gC := tacstxClamp01(c.g)
			bC := tacstxClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tacstxToByte(rC),
				G: tacstxToByte(gC),
				B: tacstxToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	invTotal := 1.0 / float64(total)
	seamDiff := tacstxSeamlessEdgeDiff(albedoImg)

	return tacstxMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		MeanHeight:       sumHeight * invTotal,
		SeamlessEdgeDiff: seamDiff,
	}
}

// tacstxSynthesizeFoam generates charcoal-black studio acoustic wedge foam tiles
// alternating horizontal and vertical sawtooth ridge orientations in a checkerboard
// pattern with ultra-matte open-cell polyurethane pore texture.
func tacstxSynthesizeFoam(
	opts tacstxOptions,
	heights []float64,
	albedoBuf []tacstxRGB,
	roughBuf, cavityBuf []float64,
) {
	n := opts.Size
	invN := 1.0 / float64(n)
	rep := opts.Repeat
	repF := float64(rep)
	wear := opts.Wear
	seed := opts.Seed

	baseFoam := tacstxRGB{0.115, 0.122, 0.135}
	if opts.HasTint {
		baseFoam = opts.TintRGB
	}
	troughCol := tacstxScaleRGB(baseFoam, 0.36)
	crestCol := tacstxLerpRGB(baseFoam, tacstxRGB{0.34, 0.35, 0.38}, 0.24)
	dustCol := tacstxRGB{0.36, 0.35, 0.32}

	const ridgesPerTile = 6.0
	poreFreq := rep * 16
	if poreFreq < 48 {
		poreFreq = 48
	}
	if poreFreq > 192 {
		poreFreq = 192
	}
	macroFreq := rep * 2
	if macroFreq < 4 {
		macroFreq = 4
	}

	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) * invN
		fv := v * repF
		ty := int(math.Floor(fv)) % rep
		lv := fv - math.Floor(fv)

		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) * invN
			idx := y*n + x

			fu := u * repF
			tx := int(math.Floor(fu)) % rep
			lu := fu - math.Floor(fu)

			// Checkerboard alternating horizontal and vertical wedge orientation.
			horizontal := ((tx + ty) & 1) == 0
			var across float64
			if horizontal {
				across = lv
			} else {
				across = lu
			}

			// Asymmetric acoustic sawtooth wedge profile (0 at troughs, 1 at peaks).
			wedgePhase := across*ridgesPerTile - math.Floor(across*ridgesPerTile)
			rawWedge := tacstxSawtoothWedge(wedgePhase, 0.44)
			// Slight polyurethane cut rounding at crest and trough root.
			wedge := tacstxSmoothMax(tacstxSmoothMin(rawWedge, 0.96, 0.045)/0.96, 0.02, 0.03)

			// Crisp butt-joint tile perimeter bevel with a narrow flat seam floor so
			// normals wrap seamlessly across the tile boundary.
			edgeX := math.Min(lu, 1.0-lu)
			edgeY := math.Min(lv, 1.0-lv)
			edgeDist := math.Min(edgeX, edgeY)
			tileBevel := tacstxSmoothstep(0.018, 0.062, edgeDist)
			seamMask := 1.0 - tileBevel

			// Open-cell polyurethane micro-pore speckle.
			poreFine := tacstxPeriodicNoise2D(u, v, poreFreq, poreFreq, seed^0x21a7)
			poreMid := tacstxPeriodicFBM(u, v, poreFreq/2, poreFreq/2, 3, seed^0x5c39)
			porePit := tacstxSmoothstep(0.62, 0.94, poreFine)
			poreSparkle := tacstxSmoothstep(0.76, 0.98, poreMid)

			// Wear: compressed/rubbed ridge crests, micro-crumbling nicks, and settled dust.
			crestMask := tacstxSmoothstep(0.72, 0.97, wedge) * tileBevel
			nickNoise := tacstxPeriodicFBM(u, v, rep*6, rep*6, 3, seed^0x77b1)
			crestNick := tacstxSmoothstep(0.74, 0.93, nickNoise) * wear * crestMask * 0.08
			dustNoise := tacstxPeriodicFBM(u, v, macroFreq, macroFreq, 3, seed^0x91e5)

			effWedge := wedge * tileBevel
			baseH := 0.10 + 0.84*effWedge
			hFinal := tacstxClamp01(baseH - porePit*0.032 + (poreMid-0.5)*0.022 - crestNick)
			heights[idx] = hFinal

			// Strong ambient occlusion in V-troughs and tile butt joints.
			troughDepth := 1.0 - effWedge
			cavityBuf[idx] = tacstxClamp01(troughDepth*0.76 + seamMask*0.18 + porePit*0.14)

			// Subtle deterministic per-tile foam batch shade variance.
			tileTone := 0.94 + 0.12*tacstxHash2D(tx, ty, seed^0x40f3)

			// Albedo: deep dark troughs -> matte charcoal flanks -> subtle open-cell crest sheen.
			col := tacstxLerpRGB(troughCol, baseFoam, tacstxSmoothstep(0.05, 0.72, wedge)*tileBevel)
			col = tacstxScaleRGB(col, tileTone*(0.92+0.14*poreMid+0.09*poreSparkle))
			col = tacstxLerpRGB(col, crestCol, crestMask*(0.30+0.42*wear))

			// Settled studio dust collects gently in troughs and worn crests.
			dustMask := tacstxClamp01((troughDepth*0.45 + crestMask*0.55) * wear * (0.45 + 0.85*dustNoise))
			col = tacstxLerpRGB(col, dustCol, dustMask*0.36)
			col = tacstxScaleRGB(col, 1.0-porePit*0.22-seamMask*0.35)
			albedoBuf[idx] = col

			// Ultra-matte open-cell polyurethane roughness (0.84..0.98).
			rVal := 0.91 + troughDepth*0.05 + porePit*0.04 - poreSparkle*0.03
			rVal -= crestMask * wear * 0.07
			rVal += seamMask * 0.04
			roughBuf[idx] = tacstxClamp(rVal, 0.78, 0.98)
		}
	}
}

// tacstxSynthesizeCeiling generates office suspended fissured mineral-fiber acoustic
// ceiling tiles framed by painted aluminum T-bar grid rails, studded with irregular
// worm-fissure acoustic trenches, scattered pinholes, and subtle yellowing wear.
func tacstxSynthesizeCeiling(
	opts tacstxOptions,
	heights []float64,
	albedoBuf []tacstxRGB,
	roughBuf, cavityBuf []float64,
) {
	n := opts.Size
	invN := 1.0 / float64(n)
	rep := opts.Repeat
	repF := float64(rep)
	wear := opts.Wear
	seed := opts.Seed

	tileBase := tacstxRGB{0.89, 0.88, 0.84}
	if opts.HasTint {
		tileBase = opts.TintRGB
	}
	fissureCol := tacstxScaleRGB(tileBase, 0.34)
	railCol := tacstxRGB{0.91, 0.92, 0.93}
	railSeamCol := tacstxRGB{0.62, 0.64, 0.67}
	yellowCol := tacstxRGB{0.78, 0.71, 0.52}
	grimeCol := tacstxRGB{0.58, 0.55, 0.49}

	const railHalfW = 0.042
	const revealW = 0.016

	granuleFreq := rep * 18
	if granuleFreq < 48 {
		granuleFreq = 48
	}
	if granuleFreq > 192 {
		granuleFreq = 192
	}
	pinFreq := rep * 7
	if pinFreq < 14 {
		pinFreq = 14
	}
	if pinFreq > 96 {
		pinFreq = 96
	}
	fissureFreq := rep * 5
	if fissureFreq < 12 {
		fissureFreq = 12
	}

	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) * invN
		fv := v * repF
		ty := int(math.Floor(fv)) % rep
		lv := fv - math.Floor(fv)

		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) * invN
			idx := y*n + x

			fu := u * repF
			tx := int(math.Floor(fu)) % rep
			lu := fu - math.Floor(fu)

			edgeX := math.Min(lu, 1.0-lu)
			edgeY := math.Min(lv, 1.0-lv)
			edgeDist := math.Min(edgeX, edgeY)

			// T-bar grid flange, reveal shadow channel, and mineral panel interior.
			railMask := 1.0 - tacstxSmoothstep(railHalfW-0.006, railHalfW+0.005, edgeDist)
			revealMask := tacstxSmoothstep(railHalfW-0.002, railHalfW+0.006, edgeDist) *
				(1.0 - tacstxSmoothstep(railHalfW+revealW-0.004, railHalfW+revealW+0.010, edgeDist))
			panelMask := tacstxSmoothstep(railHalfW+revealW-0.002, railHalfW+revealW+0.014, edgeDist)
			centerSeam := 1.0 - tacstxSmoothstep(0.002, 0.008, edgeDist)

			// Domain-warped irregular worm-fissure acoustic trenches.
			warpU := u + (tacstxPeriodicFBM(u, v, rep*3, rep*3, 2, seed^0x1234)-0.5)*0.032
			warpV := v + (tacstxPeriodicFBM(u, v, rep*3, rep*3, 2, seed^0x5678)-0.5)*0.032
			wormFieldA := tacstxPeriodicFBM(warpU, warpV, fissureFreq, fissureFreq*2, 3, seed^0x9abc)
			wormFieldB := tacstxPeriodicFBM(warpU, warpV, fissureFreq*2, fissureFreq, 2, seed^0xdef0)
			// Carve narrow meandering worm grooves where the ridge field dips sharply.
			ridgeA := 1.0 - math.Abs(wormFieldA*2.0-1.0)
			fissureMask := tacstxSmoothstep(0.84, 0.96, ridgeA) * tacstxSmoothstep(0.46, 0.72, wormFieldB) * panelMask

			// Scattered circular acoustic pinholes via periodic jittered cellular grid.
			pinDist, pinRand := tacstxPeriodicCellPoint(u, v, pinFreq, pinFreq, seed^0x3377)
			pinActive := 0.0
			if pinRand > 0.36 {
				pinRadius := 0.08 + 0.09*(pinRand-0.36)/0.64
				pinActive = (1.0 - tacstxSmoothstep(pinRadius*0.55, pinRadius, pinDist)) * panelMask
			}

			// Fine mineral-wool granular stipple across tile face.
			granule := tacstxPeriodicFBM(u, v, granuleFreq, granuleFreq, 3, seed^0x8842)
			stipple := (granule - 0.5) * 0.048 * panelMask

			// Subtle office yellowing, water-stain blotches, and edge dust wear.
			yellowField := tacstxPeriodicFBM(u, v, rep, rep, 3, seed^0x61a9)
			stainRing := tacstxSmoothstep(0.56, 0.78, yellowField)
			edgeDust := (1.0 - tacstxSmoothstep(railHalfW+revealW, railHalfW+revealW+0.14, edgeDist)) * panelMask
			tileTone := 0.975 + 0.05*tacstxHash2D(tx, ty, seed^0x2b17)

			// Compose height: raised aluminum T-bar (0.93), recessed shadow reveal (0.56),
			// flat mineral panel face (0.78) carved by worm fissures and pinholes.
			panelH := 0.78 + stipple - fissureMask*0.36 - pinActive*0.42
			railH := 0.93 - centerSeam*0.05
			h := tacstxLerp(panelH, 0.56, revealMask)
			h = tacstxLerp(h, railH, railMask)
			hFinal := tacstxClamp01(h)
			heights[idx] = hFinal

			// AO cavity: strong in T-bar reveal lip, worm fissures, pinholes, and center T-seam.
			cavityBuf[idx] = tacstxClamp01(revealMask*0.72 + fissureMask*0.78 + pinActive*0.86 + centerSeam*0.28 + (1.0-granule)*0.06*panelMask)

			// Albedo: mineral-fiber panel + fissures/pinholes + yellowing wear + satin T-bar rail.
			col := tacstxScaleRGB(tileBase, tileTone*(0.94+0.11*granule))
			yellowAmt := tacstxClamp01(wear * (0.28 + 0.72*stainRing) * 0.65)
			col = tacstxLerpRGB(col, yellowCol, yellowAmt)
			col = tacstxLerpRGB(col, grimeCol, edgeDust*wear*0.30)

			holeMask := tacstxClamp01(math.Max(fissureMask, pinActive))
			col = tacstxLerpRGB(col, fissureCol, holeMask*0.86)
			col = tacstxLerpRGB(col, grimeCol, revealMask*0.58)

			// Painted aluminum T-bar grid rail with subtle center joint and slight wear scuffs.
			railShaded := tacstxLerpRGB(railCol, railSeamCol, centerSeam*0.55)
			railScuff := tacstxPeriodicFBM(u, v, rep*4, rep*4, 2, seed^0x7c11)
			railShaded = tacstxLerpRGB(railShaded, grimeCol, wear*tacstxSmoothstep(0.62, 0.92, railScuff)*0.20)
			col = tacstxLerpRGB(col, railShaded, railMask)
			albedoBuf[idx] = col

			// Roughness: matte chalky mineral fiber (0.80..0.95) vs satin painted aluminum T-bar (0.32..0.44).
			panelRough := 0.83 + (0.5-granule)*0.08 + holeMask*0.12 + wear*stainRing*0.04
			railRough := 0.34 + wear*railScuff*0.14 + centerSeam*0.18
			rVal := tacstxLerp(panelRough, 0.88, revealMask)
			rVal = tacstxLerp(rVal, railRough, railMask)
			roughBuf[idx] = tacstxClamp(rVal, 0.24, 0.97)
		}
	}
}

// tacstxSynthesizeSlat generates modern architectural warm-oak vertical acoustic wood
// slats mounted over a dark charcoal acoustic felt backing with crisp parallel shadow
// channels and natural wood grain.
func tacstxSynthesizeSlat(
	opts tacstxOptions,
	heights []float64,
	albedoBuf []tacstxRGB,
	roughBuf, cavityBuf []float64,
) {
	n := opts.Size
	invN := 1.0 / float64(n)
	rep := opts.Repeat
	wear := opts.Wear
	seed := opts.Seed

	slatCount := rep * 4
	if slatCount < 4 {
		slatCount = 4
	}
	slatCountF := float64(slatCount)

	oakMid := tacstxRGB{0.71, 0.51, 0.31}
	if opts.HasTint {
		oakMid = opts.TintRGB
	}
	oakLight := tacstxLerpRGB(oakMid, tacstxRGB{0.92, 0.80, 0.62}, 0.26)
	oakDark := tacstxScaleRGB(oakMid, 0.62)
	oakScuff := tacstxLerpRGB(oakMid, tacstxRGB{0.84, 0.74, 0.58}, 0.38)
	feltBase := tacstxRGB{0.095, 0.100, 0.112}
	feltDust := tacstxRGB{0.24, 0.23, 0.22}

	feltFreq := slatCount * 4
	if feltFreq < 48 {
		feltFreq = 48
	}
	if feltFreq > 192 {
		feltFreq = 192
	}
	grainYFreq := rep
	if grainYFreq < 2 {
		grainYFreq = 2
	}

	const (
		slatStart = 0.16
		slatEnd   = 0.84
		bevelW    = 0.055
	)

	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) * invN

		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) * invN
			idx := y*n + x

			fu := u * slatCountF
			si := int(math.Floor(fu)) % slatCount
			sx := fu - math.Floor(fu)

			// Smoothly beveled vertical slat profile (0 in felt channel, 1 on oak face).
			leftRise := tacstxSmoothstep(slatStart-bevelW*0.5, slatStart+bevelW, sx)
			rightFall := 1.0 - tacstxSmoothstep(slatEnd-bevelW, slatEnd+bevelW*0.5, sx)
			slatMask := leftRise * rightFall
			faceMask := tacstxSmoothstep(0.75, 0.99, slatMask)
			chamferMask := tacstxSmoothstep(0.12, 0.55, slatMask) * (1.0 - tacstxSmoothstep(0.65, 0.96, slatMask))
			feltMask := 1.0 - tacstxSmoothstep(0.02, 0.22, slatMask)

			// Deterministic per-slat offset and tone so adjacent oak battens look distinct.
			slatHashA := tacstxHash2D(si, 17, seed^0x517c)
			slatHashB := tacstxHash2D(si, 43, seed^0x9e37)
			slatTone := 0.88 + 0.24*slatHashA
			slatHeightOff := (slatHashB - 0.5) * 0.026

			// Natural periodic vertical oak wood grain (rings + fine longitudinal vessels).
			grainU := u + slatHashA*0.37
			grainV := v + slatHashB*0.50
			grainWarp := tacstxPeriodicFBM(grainU, grainV, slatCount*2, grainYFreq, 3, seed^0x3b81)
			ringCoord := (sx-0.5)*3.4 + slatHashA*5.0 + (grainWarp-0.5)*2.4
			rings := 0.5 + 0.5*math.Sin(ringCoord*2.0*math.Pi)
			rings = math.Pow(tacstxClamp01(rings), 0.72)

			vessels := tacstxPeriodicNoise2D(grainU, grainV, slatCount*8, grainYFreq*3, seed^0x71d3)
			poreGroove := tacstxSmoothstep(0.74, 0.95, vessels)

			// Subtle micro-scuffs and dry-grain wear along slat faces and beveled edges.
			wearNoise := tacstxPeriodicFBM(u, v, slatCount*2, grainYFreq*2, 3, seed^0xa419)
			edgeWear := tacstxClamp01(chamferMask * wear * (0.45 + 0.95*wearNoise))

			// Dark charcoal acoustic felt fibrous micro-texture in recessed channels.
			feltFiber := tacstxPeriodicFBM(u, v, feltFreq, feltFreq, 3, seed^0xc3e1)

			// Height: recessed fibrous felt backing (0.10) vs tall beveled oak slats (0.89).
			feltH := 0.08 + feltFiber*0.045
			slatH := 0.89 + slatHeightOff + (rings-0.5)*0.018 - poreGroove*0.024
			hFinal := tacstxClamp01(tacstxLerp(feltH, slatH, slatMask))
			heights[idx] = hFinal

			// Deep parallel ambient occlusion inside the felt channels and at slat base corners.
			channelCorner := (1.0 - faceMask) * (0.45 + 0.55*(1.0-slatMask))
			cavityBuf[idx] = tacstxClamp01(feltMask*0.78 + channelCorner*0.36 + poreGroove*0.12*faceMask)

			// Oak albedo with growth rings, vessel pores, per-slat tone, and edge scuffing.
			woodCol := tacstxLerpRGB(oakDark, oakMid, rings)
			woodCol = tacstxLerpRGB(woodCol, oakLight, tacstxSmoothstep(0.62, 0.95, rings)*0.48)
			woodCol = tacstxScaleRGB(woodCol, slatTone*(1.0-poreGroove*0.18))
			woodCol = tacstxLerpRGB(woodCol, oakScuff, edgeWear*0.58)
			woodCol = tacstxLerpRGB(woodCol, oakDark, chamferMask*0.16*(1.0-wear*0.5))

			// Felt albedo with subtle fibrous variation and optional channel dust from wear.
			feltCol := tacstxScaleRGB(feltBase, 0.84+0.32*feltFiber)
			feltCol = tacstxLerpRGB(feltCol, feltDust, wear*tacstxSmoothstep(0.42, 0.86, wearNoise)*0.26)

			albedoBuf[idx] = tacstxLerpRGB(feltCol, woodCol, slatMask)

			// Roughness: satin oiled oak (0.42..0.58) vs ultra-matte acoustic felt (0.90..0.97).
			woodRough := 0.44 + (1.0-rings)*0.09 + poreGroove*0.12 + wear*wearNoise*0.14 + edgeWear*0.10
			feltRough := 0.90 + feltFiber*0.07
			roughBuf[idx] = tacstxClamp(tacstxLerp(feltRough, woodRough, slatMask), 0.30, 0.98)
		}
	}
}

func tacstxSawtoothWedge(phase, peakPos float64) float64 {
	if phase <= 0 || phase >= 1 {
		return 0
	}
	if phase < peakPos {
		return phase / peakPos
	}
	return (1.0 - phase) / (1.0 - peakPos)
}

func tacstxSmoothMin(a, b, k float64) float64 {
	if k <= 0 {
		return math.Min(a, b)
	}
	h := tacstxClamp01(0.5 + 0.5*(b-a)/k)
	return b*(1.0-h) + a*h - k*h*(1.0-h)
}

func tacstxSmoothMax(a, b, k float64) float64 {
	return -tacstxSmoothMin(-a, -b, k)
}

func tacstxSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tacstxClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tacstxQuintic(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tacstxHashU64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func tacstxHash2D(ix, iy int, seed int64) float64 {
	h := tacstxHashU64(uint64(ix)*0x9e3779b185ebca87 ^ uint64(iy)*0xc2b2ae3d27d4eb4f ^ uint64(seed))
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tacstxPeriodicNoise2D(u, v float64, periodX, periodY int, seed int64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	fx := u * float64(periodX)
	fy := v * float64(periodY)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := tacstxQuintic(fx - math.Floor(fx))
	ty := tacstxQuintic(fy - math.Floor(fy))

	x0 := ((ix % periodX) + periodX) % periodX
	x1 := (x0 + 1) % periodX
	y0 := ((iy % periodY) + periodY) % periodY
	y1 := (y0 + 1) % periodY

	n00 := tacstxHash2D(x0, y0, seed)
	n10 := tacstxHash2D(x1, y0, seed)
	n01 := tacstxHash2D(x0, y1, seed)
	n11 := tacstxHash2D(x1, y1, seed)

	nx0 := tacstxLerp(n00, n10, tx)
	nx1 := tacstxLerp(n01, n11, tx)
	return tacstxLerp(nx0, nx1, ty)
}

func tacstxPeriodicFBM(u, v float64, baseX, baseY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	px := baseX
	py := baseY
	for i := 0; i < octaves; i++ {
		sum += amp * tacstxPeriodicNoise2D(u, v, px, py, seed+int64(i)*1013)
		ampSum += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

// tacstxPeriodicCellPoint returns the Euclidean distance to the nearest jittered
// periodic cell center and a deterministic [0,1) attribute for that cell.
func tacstxPeriodicCellPoint(u, v float64, periodX, periodY int, seed int64) (float64, float64) {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	fx := u * float64(periodX)
	fy := v * float64(periodY)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))

	bestDist := 10.0
	bestRand := 0.0
	for dy := -1; dy <= 1; dy++ {
		cy := iy + dy
		wy := ((cy % periodY) + periodY) % periodY
		for dx := -1; dx <= 1; dx++ {
			cx := ix + dx
			wx := ((cx % periodX) + periodX) % periodX

			px := float64(cx) + 0.2 + 0.6*tacstxHash2D(wx, wy, seed^0x1357)
			py := float64(cy) + 0.2 + 0.6*tacstxHash2D(wx, wy, seed^0x2468)
			ddx := fx - px
			ddy := fy - py
			d := math.Hypot(ddx, ddy)
			if d < bestDist {
				bestDist = d
				bestRand = tacstxHash2D(wx, wy, seed^0x369c)
			}
		}
	}
	return bestDist, bestRand
}

func tacstxLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tacstxLerpRGB(a, b tacstxRGB, t float64) tacstxRGB {
	return tacstxRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tacstxScaleRGB(c tacstxRGB, s float64) tacstxRGB {
	return tacstxRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tacstxClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tacstxClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tacstxToByte(v float64) uint8 {
	v = tacstxClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tacstxSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		cL := img.NRGBAAt(0, y)
		cR := img.NRGBAAt(w-1, y)
		sum += (math.Abs(float64(cL.R)-float64(cR.R)) +
			math.Abs(float64(cL.G)-float64(cR.G)) +
			math.Abs(float64(cL.B)-float64(cR.B))) / (3.0 * 255.0)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += (math.Abs(float64(cT.R)-float64(cB.R)) +
			math.Abs(float64(cT.G)-float64(cB.G)) +
			math.Abs(float64(cT.B)-float64(cB.B))) / (3.0 * 255.0)
		count++
	}
	return sum / float64(count)
}

func tacstxGraySeamlessEdgeDiff(img *image.Gray) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		cL := img.GrayAt(0, y).Y
		cR := img.GrayAt(w-1, y).Y
		sum += math.Abs(float64(cL)-float64(cR)) / 255.0
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.GrayAt(x, 0).Y
		cB := img.GrayAt(x, h-1).Y
		sum += math.Abs(float64(cT)-float64(cB)) / 255.0
		count++
	}
	return sum / float64(count)
}

func tacstxWritePNG(path string, img image.Image) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create directory %s: %w", dir, err)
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
