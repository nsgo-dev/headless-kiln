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

const (
	tcnvfDefaultSize   = 512
	tcnvfMinSize       = 16
	tcnvfMaxSize       = 4096
	tcnvfDefaultRepeat = 4
	tcnvfMinRepeat     = 1
	tcnvfMaxRepeat     = 32
	tcnvfDefaultWear   = 0.25
	tcnvfMinWear       = 0.0
	tcnvfMaxWear       = 1.0
	tcnvfDefaultSeed   = int64(42)
)

type tcnvfStyle string

const (
	tcnvfStyleSailcloth tcnvfStyle = "sailcloth"
	tcnvfStyleTent      tcnvfStyle = "tent"
	tcnvfStyleBurlap    tcnvfStyle = "burlap"
)

var tcnvfStyles = []string{
	string(tcnvfStyleSailcloth),
	string(tcnvfStyleTent),
	string(tcnvfStyleBurlap),
}

var TexcanvasfabricCommand = &clikit.Command{
	Name:    "texcanvasfabric",
	Summary: "Synthesize seamless procedural sailcloth canvas, waxed military tent duck cloth, and coarse woven burlap PBR textures",
	Define:  tcnvfDefine,
}

type tcnvfOptions struct {
	Style   tcnvfStyle
	Width   int
	Height  int
	Repeat  int
	TintHex string
	HasTint bool
	TintRGB tcnvfRGB
	Wear    float64
	Seed    int64
}

type tcnvfRGB struct {
	r, g, b float64
}

type tcnvfSample struct {
	albedo    tcnvfRGB
	height    float64
	roughness float64
	creviceAO float64
}

type tcnvfMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.NRGBA
	ao               *image.NRGBA
	height           *image.NRGBA
	meanLuminance    float64
	meanRoughness    float64
	meanAO           float64
	meanHeight       float64
	contrastStdDev   float64
	seamlessEdgeDiff float64
}

type tcnvfResult struct {
	clikit.Result
	OutDir           string  `json:"outDir"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"style"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MeanHeight       float64 `json:"meanHeight"`
	ContrastStdDev   float64 `json:"contrastStdDev"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

func tcnvfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tint     string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for albedo.png, normal.png, roughness.png, ao.png, and height.png (required)")
	fs.StringVar(&styleStr, "style", string(tcnvfStyleSailcloth), "canvas fabric `style` ("+strings.Join(tcnvfStyles, ", ")+")")
	size := clikit.SizeVar(fs, tcnvfDefaultSize, tcnvfMinSize, tcnvfMaxSize)
	fs.IntVar(&repeat, "repeat", tcnvfDefaultRepeat, fmt.Sprintf("macro weave and seam `repeat` count per tile (%d..%d)", tcnvfMinRepeat, tcnvfMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional hex color `#RRGGBB` override for fabric dye tint")
	fs.Float64Var(&wear, "wear", tcnvfDefaultWear, fmt.Sprintf("fading, creasing, staining, or fraying `wear` intensity (%g..%g)", tcnvfMinWear, tcnvfMaxWear))
	fs.Int64Var(&seed, "seed", tcnvfDefaultSeed, "deterministic integer `seed` for yarn, slub, and weathering variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex canvasfabric takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex canvasfabric requires -o <directory>")
		}

		style, err := tcnvfParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tcnvfMinRepeat || repeat > tcnvfMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tcnvfMinRepeat, tcnvfMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tcnvfMinWear || wear > tcnvfMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tcnvfMinWear, tcnvfMaxWear, wear)
		}

		var tintRGB tcnvfRGB
		var tintHex string
		hasTint := false
		if strings.TrimSpace(tint) != "" {
			parsed, normalized, err := tcnvfParseHexColor(tint)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			tintRGB = parsed
			tintHex = normalized
			hasTint = true
		}

		opts := tcnvfOptions{
			Style:   style,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			TintHex: tintHex,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tcnvfSynthesize(opts)

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", outDir, err)
		}

		albedoPath := filepath.Join(outDir, "albedo.png")
		normalPath := filepath.Join(outDir, "normal.png")
		roughPath := filepath.Join(outDir, "roughness.png")
		aoPath := filepath.Join(outDir, "ao.png")
		heightPath := filepath.Join(outDir, "height.png")

		outputs := []struct {
			path string
			img  *image.NRGBA
		}{
			{albedoPath, maps.albedo},
			{normalPath, maps.normal},
			{roughPath, maps.roughness},
			{aoPath, maps.ao},
			{heightPath, maps.height},
		}
		for _, item := range outputs {
			if err := tcnvfWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tcnvfResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texcanvasfabric"},
			OutDir:           outDir,
			Albedo:           albedoPath,
			Normal:           normalPath,
			Roughness:        roughPath,
			AO:               aoPath,
			Height:           heightPath,
			Style:            string(opts.Style),
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Tint:             opts.TintHex,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.meanLuminance,
			MeanRoughness:    maps.meanRoughness,
			MeanAO:           maps.meanAO,
			MeanHeight:       maps.meanHeight,
			ContrastStdDev:   maps.contrastStdDev,
			SeamlessEdgeDiff: maps.seamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				outDir, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.meanLuminance, maps.meanRoughness, maps.meanAO, maps.seamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcnvfParseStyle(s string) (tcnvfStyle, error) {
	switch tcnvfStyle(strings.ToLower(strings.TrimSpace(s))) {
	case tcnvfStyleSailcloth:
		return tcnvfStyleSailcloth, nil
	case tcnvfStyleTent:
		return tcnvfStyleTent, nil
	case tcnvfStyleBurlap:
		return tcnvfStyleBurlap, nil
	default:
		return "", fmt.Errorf("unknown style %q (want %s)", s, strings.Join(tcnvfStyles, ", "))
	}
}

func tcnvfParseHexColor(s string) (tcnvfRGB, string, error) {
	clean := strings.TrimSpace(s)
	clean = strings.TrimPrefix(clean, "#")
	if len(clean) != 6 {
		return tcnvfRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(clean, 16, 32)
	if err != nil {
		return tcnvfRGB{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tcnvfRGB{r: r, g: g, b: b}, "#" + strings.ToLower(clean), nil
}

func tcnvfWritePNG(path string, img *image.NRGBA) error {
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

func tcnvfSynthesize(opts tcnvfOptions) tcnvfMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	albedos := make([]tcnvfRGB, total)
	heights := make([]float64, total)
	roughs := make([]float64, total)
	creviceAOs := make([]float64, total)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	for y := 0; y < h; y++ {
		v := float64(y) * invH
		row := y * w
		for x := 0; x < w; x++ {
			u := float64(x) * invW
			s := tcnvfEvalSample(u, v, opts)
			idx := row + x
			albedos[idx] = s.albedo
			heights[idx] = tcnvfClamp01(s.height)
			roughs[idx] = tcnvfClamp01(s.roughness)
			creviceAOs[idx] = tcnvfClamp01(s.creviceAO)
		}
	}

	rect := image.Rect(0, 0, w, h)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	// Scale tangent-space normal strength consistently across resolutions.
	normalStrength := 2.6
	switch opts.Style {
	case tcnvfStyleSailcloth:
		normalStrength = 2.1
	case tcnvfStyleTent:
		normalStrength = 2.7
	case tcnvfStyleBurlap:
		normalStrength = 3.4
	}
	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	gradScaleX := max(normalStrength*(float64(w)/256.0), 0.85)
	gradScaleY := max(normalStrength*(float64(h)/256.0), 0.85)

	aoRad := max(1, min(w, h)/96)
	aoOffsets := [8][2]int{
		{aoRad, 0}, {-aoRad, 0}, {0, aoRad}, {0, -aoRad},
		{aoRad, aoRad}, {-aoRad, aoRad}, {aoRad, -aoRad}, {-aoRad, -aoRad},
	}

	var sumLuma, sumLuma2, sumRough, sumAO, sumHeight float64

	for y := 0; y < h; y++ {
		ym1 := (y - 1 + h) % h
		yp1 := (y + 1) % h
		row := y * w
		for x := 0; x < w; x++ {
			xm1 := (x - 1 + w) % w
			xp1 := (x + 1) % w
			idx := row + x

			c := albedos[idx]
			cr := tcnvfClamp01(c.r)
			cg := tcnvfClamp01(c.g)
			cb := tcnvfClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tcnvfToByte(cr),
				G: tcnvfToByte(cg),
				B: tcnvfToByte(cb),
				A: 255,
			})

			lum := 0.2126*cr + 0.7152*cg + 0.0722*cb
			sumLuma += lum
			sumLuma2 += lum * lum

			// Toroidal 3x3 Sobel normal gradient.
			hTL := heights[ym1*w+xm1]
			hT := heights[ym1*w+x]
			hTR := heights[ym1*w+xp1]
			hL := heights[row+xm1]
			hC := heights[idx]
			hR := heights[row+xp1]
			hBL := heights[yp1*w+xm1]
			hB := heights[yp1*w+x]
			hBR := heights[yp1*w+xp1]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScaleX
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScaleY

			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tcnvfToByte(nx*0.5 + 0.5),
				G: tcnvfToByte(ny*0.5 + 0.5),
				B: tcnvfToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Combine geometric crevice AO with toroidal height-cavity AO.
			var occ float64
			for _, off := range aoOffsets {
				sx := (x + off[0] + w) % w
				sy := (y + off[1] + h) % h
				diff := heights[sy*w+sx] - hC
				if diff > 0 {
					occ += diff
				}
			}
			cavityAO := tcnvfClamp01(1.0 - (occ/8.0)*1.75)
			aoVal := tcnvfClamp01(creviceAOs[idx] * (0.35 + 0.65*cavityAO))

			rVal := roughs[idx]
			r8 := tcnvfToByte(rVal)
			ao8 := tcnvfToByte(aoVal)
			h8 := tcnvfToByte(hC)

			roughImg.SetNRGBA(x, y, color.NRGBA{R: r8, G: r8, B: r8, A: 255})
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ao8, G: ao8, B: ao8, A: 255})
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			sumRough += rVal
			sumAO += aoVal
			sumHeight += hC
		}
	}

	invTotal := 1.0 / float64(total)
	meanLum := sumLuma * invTotal
	variance := sumLuma2*invTotal - meanLum*meanLum
	if variance < 0 {
		variance = 0
	}

	return tcnvfMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		ao:               aoImg,
		height:           heightImg,
		meanLuminance:    meanLum,
		meanRoughness:    sumRough * invTotal,
		meanAO:           sumAO * invTotal,
		meanHeight:       sumHeight * invTotal,
		contrastStdDev:   math.Sqrt(variance),
		seamlessEdgeDiff: tcnvfSeamlessEdgeDiff(albedoImg),
	}
}

func tcnvfEvalSample(u, v float64, opts tcnvfOptions) tcnvfSample {
	u = tcnvfWrap01(u)
	v = tcnvfWrap01(v)
	switch opts.Style {
	case tcnvfStyleSailcloth:
		return tcnvfEvalSailcloth(u, v, opts)
	case tcnvfStyleTent:
		return tcnvfEvalTent(u, v, opts)
	case tcnvfStyleBurlap:
		return tcnvfEvalBurlap(u, v, opts)
	default:
		return tcnvfEvalSailcloth(u, v, opts)
	}
}

// tcnvfEvalSailcloth synthesizes tight heavy unbleached cream cotton plain-weave
// sailcloth with horizontal stitched panel seams, salt-air fading, and matte fibrous yarn micro-texture.
func tcnvfEvalSailcloth(u, v float64, opts tcnvfOptions) tcnvfSample {
	seed := uint64(opts.Seed) ^ 0x5a11c107b001
	rep := opts.Repeat
	threads := rep * 12
	ft := float64(threads)
	wear := opts.Wear

	// Subtle organic warp distortion so yarns weave naturally while preserving periodicity.
	wobbleU := (tcnvfPeriodicFBM(u, v, rep*2, rep*2, 2, seed+11) - 0.5) * 0.0022
	wobbleV := (tcnvfPeriodicFBM(u, v, rep*2, rep*2, 2, seed+23) - 0.5) * 0.0022
	uw := tcnvfWrap01(u + wobbleU)
	vw := tcnvfWrap01(v + wobbleV)

	gx := uw * ft
	gy := vw * ft
	ix := int(math.Floor(gx)) % threads
	iy := int(math.Floor(gy)) % threads
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	// Per-yarn subtle tonal & thickness variation (periodic via modulo thread index).
	warpVar := tcnvfHashFloat(ix, 0, seed+37) - 0.5
	weftVar := tcnvfHashFloat(0, iy, seed+53) - 0.5

	// Plain weave (1/1): warp on top when (ix+iy)%2 == 0.
	warpOnTop := (ix+iy)&1 == 0

	// Tight rounded yarn cross-sections.
	warpWidth := 0.45 + warpVar*0.03
	weftWidth := 0.45 + weftVar*0.03
	dWarp := math.Abs(fx-0.5) / warpWidth
	dWeft := math.Abs(fy-0.5) / weftWidth

	warpCross := 0.0
	if dWarp < 1.0 {
		warpCross = math.Pow(math.Cos(dWarp*math.Pi*0.5), 0.65)
	}
	weftCross := 0.0
	if dWeft < 1.0 {
		weftCross = math.Pow(math.Cos(dWeft*math.Pi*0.5), 0.65)
	}

	// Longitudinal undulation as yarns pass over and under each other.
	warpArch := 0.5 + 0.5*math.Cos((fy-0.5)*math.Pi)
	weftArch := 0.5 + 0.5*math.Cos((fx-0.5)*math.Pi)

	var warpH, weftH float64
	if warpOnTop {
		warpH = warpCross * (0.62 + 0.34*warpArch)
		weftH = weftCross * (0.34 + 0.24*(1.0-weftArch))
	} else {
		weftH = weftCross * (0.62 + 0.34*weftArch)
		warpH = warpCross * (0.34 + 0.24*(1.0-warpArch))
	}

	// Spun cotton micro-fibers aligned along each yarn axis.
	warpFibers := tcnvfPeriodicValueNoise(uw, vw, threads*4, threads, seed+71) - 0.5
	weftFibers := tcnvfPeriodicValueNoise(uw, vw, threads, threads*4, seed+89) - 0.5
	fineFuzz := tcnvfPeriodicValueNoise(u, v, threads*2, threads*2, seed+103) - 0.5

	isWarp := warpH >= weftH
	baseH := math.Max(warpH, weftH)
	yarnFiber := weftFibers
	yarnTone := weftVar
	if isWarp {
		yarnFiber = warpFibers
		yarnTone = warpVar
	}

	// Slight weave height + spun micro-relief.
	height := 0.16 + 0.56*baseH + yarnFiber*0.045 + fineFuzz*0.02
	creviceAO := tcnvfClamp01(0.48 + 0.52*tcnvfSmoothstep(0.08, 0.72, baseH))

	// Horizontal flat-felled stitched panel seams (exact repeat panels along v).
	panelCount := rep
	pv := tcnvfWrap01(v * float64(panelCount))
	seamBand := 0.068
	seamLap := 0.0
	if pv < seamBand {
		// Smooth lapped thickness step with crisp edge tuck.
		seamLap = tcnvfSmoothstep(0.0, 0.012, pv) * (1.0 - tcnvfSmoothstep(seamBand-0.014, seamBand, pv))
		height += seamLap * 0.095
		// Crease shadow right along both seam edges.
		edgeDist := math.Min(pv, seamBand-pv)
		edgeShadow := 1.0 - tcnvfSmoothstep(0.0, 0.009, edgeDist)
		height -= edgeShadow * 0.045
		creviceAO *= 1.0 - edgeShadow*0.32
	}

	// Twin parallel rows of stitched sail twine inside the lapped seam.
	stitchMask := 0.0
	needleHole := 0.0
	if pv < seamBand {
		stitchFreq := rep * 18
		su := tcnvfWrap01(u * float64(stitchFreq))
		for _, rowV := range [2]float64{0.018, 0.050} {
			dv := math.Abs(pv - rowV)
			if dv < 0.0085 {
				// Elongated raised twine dash in the middle of each stitch cell.
				dashU := tcnvfSmoothstep(0.14, 0.24, su) * (1.0 - tcnvfSmoothstep(0.76, 0.86, su))
				dashV := 1.0 - tcnvfSmoothstep(0.0, 0.0055, dv)
				stitchMask = math.Max(stitchMask, dashU*dashV)

				// Needle puncture dimples at both ends of each stitch.
				endDist := math.Min(math.Abs(su-0.15), math.Abs(su-0.85))
				holeU := 1.0 - tcnvfSmoothstep(0.0, 0.09, endDist)
				holeV := 1.0 - tcnvfSmoothstep(0.0, 0.0045, dv)
				needleHole = math.Max(needleHole, holeU*holeV)
			}
		}
	}
	height += stitchMask * 0.085
	height -= needleHole * 0.11
	creviceAO *= 1.0 - needleHole*0.52

	// Salt-air sun bleaching & sea-spray mottling.
	macroFade := tcnvfPeriodicFBM(u, v, rep, rep, 3, seed+131)
	saltStreak := tcnvfPeriodicFBM(u, v, rep*2, rep, 3, seed+149)
	bleach := tcnvfClamp01((macroFade*0.65 + saltStreak*0.35) * (0.25 + 0.75*wear))
	grime := tcnvfClamp01((1.0-macroFade)*wear*0.55) * (0.35 + 0.65*(1.0-creviceAO))

	// Base unbleached cream cotton palette.
	valleyCol := tcnvfRGB{0.62, 0.56, 0.45}
	midCol := tcnvfRGB{0.83, 0.78, 0.68}
	crownCol := tcnvfRGB{0.90, 0.86, 0.77}
	saltBleachCol := tcnvfRGB{0.94, 0.92, 0.87}
	grimeCol := tcnvfRGB{0.56, 0.52, 0.44}
	twineCol := tcnvfRGB{0.91, 0.87, 0.78}

	col := tcnvfMixRGB(valleyCol, midCol, tcnvfSmoothstep(0.05, 0.55, baseH))
	col = tcnvfMixRGB(col, crownCol, tcnvfSmoothstep(0.55, 0.95, baseH))
	col = tcnvfScaleRGB(col, 1.0+yarnTone*0.08+yarnFiber*0.07+fineFuzz*0.03)

	if opts.HasTint {
		col = tcnvfApplyTint(col, opts.TintRGB, 0.82)
	}

	// Apply salt-air fading, seam darkening, twine highlight, and grime.
	col = tcnvfMixRGB(col, saltBleachCol, bleach*0.38)
	col = tcnvfMixRGB(col, grimeCol, grime*0.42)
	col = tcnvfScaleRGB(col, 1.0-seamLap*0.03)
	col = tcnvfMixRGB(col, twineCol, stitchMask*0.65)
	col = tcnvfScaleRGB(col, 1.0-needleHole*0.55)

	// Matte fibrous cotton roughness.
	roughness := 0.84 + (1.0-baseH)*0.08 + wear*0.05 + fineFuzz*0.04 - stitchMask*0.06
	return tcnvfSample{
		albedo:    col,
		height:    tcnvfClamp01(height),
		roughness: tcnvfClamp01(roughness),
		creviceAO: tcnvfClamp01(creviceAO),
	}
}

// tcnvfEvalTent synthesizes rugged olive-drab waxed military tent duck canvas
// with crisp 2/2 warp/weft basket weave, subtle crease wrinkles, rain-stained darkening,
// and semi-matte waxed-cloth sheen.
func tcnvfEvalTent(u, v float64, opts tcnvfOptions) tcnvfSample {
	seed := uint64(opts.Seed) ^ 0x7e47d0c40002
	rep := opts.Repeat
	// 2/2 basket weave: each macro basket block contains 2 paired yarns.
	blocks := rep * 8
	yarns := blocks * 2
	fyCount := float64(yarns)
	wear := opts.Wear

	// Subtle canvas tension warp.
	wobbleU := (tcnvfPeriodicFBM(u, v, rep*2, rep*2, 2, seed+17) - 0.5) * 0.0018
	wobbleV := (tcnvfPeriodicFBM(u, v, rep*2, rep*2, 2, seed+29) - 0.5) * 0.0018
	uw := tcnvfWrap01(u + wobbleU)
	vw := tcnvfWrap01(v + wobbleV)

	gx := uw * fyCount
	gy := vw * fyCount
	ix := int(math.Floor(gx)) % yarns
	iy := int(math.Floor(gy)) % yarns
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	// Basket block indices (paired threads share over/under state).
	bx := ix / 2
	by := iy / 2
	warpOnTop := (bx+by)&1 == 0

	// Position within the 2-thread basket span [0, 1) for arching over crossing pairs.
	blockU := tcnvfWrap01(uw * float64(blocks))
	blockV := tcnvfWrap01(vw * float64(blocks))

	// Crisp paired duck-canvas yarn profile.
	dWarp := math.Abs(fx-0.5) / 0.47
	dWeft := math.Abs(fy-0.5) / 0.47
	warpCross := 0.0
	if dWarp < 1.0 {
		warpCross = math.Pow(math.Cos(dWarp*math.Pi*0.5), 0.52)
	}
	weftCross := 0.0
	if dWeft < 1.0 {
		weftCross = math.Pow(math.Cos(dWeft*math.Pi*0.5), 0.52)
	}

	warpArch := 0.5 + 0.5*math.Cos((blockV-0.5)*math.Pi)
	weftArch := 0.5 + 0.5*math.Cos((blockU-0.5)*math.Pi)

	var warpH, weftH float64
	if warpOnTop {
		warpH = warpCross * (0.64 + 0.34*warpArch)
		weftH = weftCross * (0.30 + 0.22*(1.0-weftArch))
	} else {
		weftH = weftCross * (0.64 + 0.34*weftArch)
		warpH = warpCross * (0.30 + 0.22*(1.0-warpArch))
	}

	warpVar := tcnvfHashFloat(ix, 1, seed+41) - 0.5
	weftVar := tcnvfHashFloat(1, iy, seed+59) - 0.5
	warpFiber := tcnvfPeriodicValueNoise(uw, vw, yarns*3, yarns, seed+73) - 0.5
	weftFiber := tcnvfPeriodicValueNoise(uw, vw, yarns, yarns*3, seed+97) - 0.5

	isWarp := warpH >= weftH
	baseH := math.Max(warpH, weftH)
	yarnTone := weftVar
	yarnFiber := weftFiber
	if isWarp {
		yarnTone = warpVar
		yarnFiber = warpFiber
	}

	// Crease wrinkles: multi-scale periodic ridged folds across the waxed canvas.
	creaseA := tcnvfPeriodicRidged(u, v, rep, rep, 3, seed+113)
	creaseB := tcnvfPeriodicRidged(tcnvfWrap01(u+v), tcnvfWrap01(v), rep, rep*2, 2, seed+137)
	creaseHeight := (creaseA*0.65 + creaseB*0.35 - 0.35) * (0.12 + 0.16*wear)
	// Sharp crease peaks produce pale waxed-canvas chalking marks.
	chalkMask := tcnvfSmoothstep(0.62, 0.90, creaseA*0.6+creaseB*0.4) * (0.20 + 0.80*wear)

	// Vertically streaked rain stains & damp wax darkening.
	rainNoise := tcnvfPeriodicFBM(u, v, rep*2, rep, 3, seed+163)
	stainMask := tcnvfSmoothstep(0.46, 0.78, rainNoise) * (0.30 + 0.70*wear)
	waxPatch := tcnvfPeriodicFBM(u, v, rep, rep, 2, seed+191)

	height := 0.22 + 0.50*baseH + creaseHeight + yarnFiber*0.035
	creviceAO := tcnvfClamp01(0.52 + 0.48*tcnvfSmoothstep(0.06, 0.68, baseH))
	// Crease troughs slightly deepen AO.
	if creaseHeight < 0 {
		creviceAO *= 1.0 + creaseHeight*0.8
	}

	// Military olive-drab waxed duck palette.
	valleyCol := tcnvfRGB{0.19, 0.22, 0.13}
	midCol := tcnvfRGB{0.31, 0.35, 0.22}
	crownCol := tcnvfRGB{0.39, 0.43, 0.28}
	chalkCol := tcnvfRGB{0.58, 0.60, 0.46}
	rainCol := tcnvfRGB{0.18, 0.20, 0.12}

	col := tcnvfMixRGB(valleyCol, midCol, tcnvfSmoothstep(0.08, 0.52, baseH))
	col = tcnvfMixRGB(col, crownCol, tcnvfSmoothstep(0.52, 0.94, baseH))
	col = tcnvfScaleRGB(col, 1.0+yarnTone*0.09+yarnFiber*0.06)

	if opts.HasTint {
		col = tcnvfApplyTint(col, opts.TintRGB, 0.82)
	}

	// Rain-stained darkening and waxed crease chalking.
	col = tcnvfMixRGB(col, rainCol, stainMask*0.42)
	col = tcnvfMixRGB(col, chalkCol, chalkMask*0.36)

	// Semi-matte waxed-cloth sheen: smoother on intact waxed/rain-darkened crowns,
	// rougher in weave valleys and chalked wear creases.
	roughness := 0.56 - (waxPatch-0.5)*0.10 - stainMask*0.10 + (1.0-baseH)*0.14 + chalkMask*0.18 + wear*0.04
	return tcnvfSample{
		albedo:    col,
		height:    tcnvfClamp01(height),
		roughness: tcnvfClamp01(roughness),
		creviceAO: tcnvfClamp01(creviceAO),
	}
}

// tcnvfEvalBurlap synthesizes coarse open-weave jute sackcloth with thick irregular
// slubbed brown fibers, deep shadowed pinholes between crossing threads, and high rough fuzzy texture.
func tcnvfEvalBurlap(u, v float64, opts tcnvfOptions) tcnvfSample {
	seed := uint64(opts.Seed) ^ 0xb041a9000003
	rep := opts.Repeat
	threads := rep * 6
	ft := float64(threads)
	wear := opts.Wear

	// Coarse organic sway of loose jute strands.
	swayU := (tcnvfPeriodicFBM(u, v, rep*2, rep*2, 2, seed+19) - 0.5) * (0.008 + 0.006*wear)
	swayV := (tcnvfPeriodicFBM(u, v, rep*2, rep*2, 2, seed+31) - 0.5) * (0.008 + 0.006*wear)
	uw := tcnvfWrap01(u + swayU)
	vw := tcnvfWrap01(v + swayV)

	gx := uw * ft
	gy := vw * ft
	ix := int(math.Floor(gx)) % threads
	iy := int(math.Floor(gy)) % threads
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	// Per-thread center jitter (keeps yarns inside their cell while looking hand-loomed).
	warpCenter := 0.5 + (tcnvfHashFloat(ix, 2, seed+43)-0.5)*0.12
	weftCenter := 0.5 + (tcnvfHashFloat(2, iy, seed+61)-0.5)*0.12

	// Irregular slubs (thick/thin bulges) varying periodically along each yarn axis.
	warpSlub := tcnvfPeriodicValueNoise(float64(ix)/ft, vw, threads, threads*2, seed+79)
	weftSlub := tcnvfPeriodicValueNoise(uw, float64(iy)/ft, threads*2, threads, seed+101)

	// Open weave: yarn half-width is significantly smaller than 0.5 so deep pinholes open up.
	warpRad := 0.25 + warpSlub*0.11 + (tcnvfHashFloat(ix, 3, seed+107)-0.5)*0.04
	weftRad := 0.25 + weftSlub*0.11 + (tcnvfHashFloat(3, iy, seed+109)-0.5)*0.04

	// Fuzzy stray fibers along yarn edges.
	fuzz := tcnvfPeriodicValueNoise(u, v, threads*6, threads*6, seed+127)
	edgeFuzz := (fuzz - 0.5) * (0.055 + 0.045*wear)

	dWarp := math.Abs(fx-warpCenter) / math.Max(0.12, warpRad+edgeFuzz)
	dWeft := math.Abs(fy-weftCenter) / math.Max(0.12, weftRad+edgeFuzz)

	warpCross := 0.0
	if dWarp < 1.0 {
		warpCross = math.Pow(math.Cos(dWarp*math.Pi*0.5), 0.72)
	}
	weftCross := 0.0
	if dWeft < 1.0 {
		weftCross = math.Pow(math.Cos(dWeft*math.Pi*0.5), 0.72)
	}

	// Plain weave over/under crossing.
	warpOnTop := (ix+iy)&1 == 0
	warpArch := 0.5 + 0.5*math.Cos((fy-weftCenter)*math.Pi)
	weftArch := 0.5 + 0.5*math.Cos((fx-warpCenter)*math.Pi)

	// Diagonal twisted jute ply ridges along each strand.
	warpTwist := 0.5 + 0.5*math.Sin((vw*ft*3.0+fx*2.0)*math.Pi*2.0)
	weftTwist := 0.5 + 0.5*math.Sin((uw*ft*3.0+fy*2.0)*math.Pi*2.0)

	var warpH, weftH float64
	if warpOnTop {
		warpH = warpCross * (0.60 + 0.34*warpArch + warpTwist*0.08)
		weftH = weftCross * (0.28 + 0.22*(1.0-weftArch) + weftTwist*0.05)
	} else {
		weftH = weftCross * (0.60 + 0.34*weftArch + weftTwist*0.08)
		warpH = warpCross * (0.28 + 0.22*(1.0-warpArch) + warpTwist*0.05)
	}

	isWarp := warpH >= weftH
	baseH := math.Max(warpH, weftH)
	coverage := math.Max(warpCross, weftCross)
	pinhole := 1.0 - tcnvfSmoothstep(0.02, 0.26, coverage)

	// Longitudinal coarse bast fiber striations.
	warpTone := tcnvfHashFloat(ix, 5, seed+151) - 0.5
	weftTone := tcnvfHashFloat(5, iy, seed+167) - 0.5
	warpStrand := tcnvfPeriodicValueNoise(uw, vw, threads*5, threads, seed+179) - 0.5
	weftStrand := tcnvfPeriodicValueNoise(uw, vw, threads, threads*5, seed+193) - 0.5

	yarnTone := weftTone
	yarnStrand := weftStrand
	if isWarp {
		yarnTone = warpTone
		yarnStrand = warpStrand
	}

	// Deep drop in pinholes, thick bumpy relief on jute strands.
	height := 0.04 + 0.84*tcnvfClamp01(baseH) + yarnStrand*0.065 + (fuzz-0.5)*0.03
	height = tcnvfLerp(height, 0.03+fuzz*0.03, pinhole)

	// Deep shadowed AO inside pinholes and around thread crossings.
	creviceAO := tcnvfLerp(0.42+0.58*tcnvfSmoothstep(0.08, 0.72, baseH), 0.12+fuzz*0.06, pinhole)

	// Raw jute sackcloth palette.
	pinholeCol := tcnvfRGB{0.11, 0.08, 0.05}
	darkFiber := tcnvfRGB{0.37, 0.27, 0.17}
	midJute := tcnvfRGB{0.56, 0.43, 0.28}
	dryJute := tcnvfRGB{0.68, 0.55, 0.38}
	dustFade := tcnvfRGB{0.64, 0.57, 0.45}

	col := tcnvfMixRGB(darkFiber, midJute, tcnvfSmoothstep(0.10, 0.55, baseH))
	col = tcnvfMixRGB(col, dryJute, tcnvfSmoothstep(0.55, 0.96, baseH))
	col = tcnvfScaleRGB(col, 1.0+yarnTone*0.20+yarnStrand*0.16+(fuzz-0.5)*0.08)

	if opts.HasTint {
		col = tcnvfApplyTint(col, opts.TintRGB, 0.82)
	}

	// Weathering: dusty pale fibers & frayed wear blotches.
	macroWear := tcnvfPeriodicFBM(u, v, rep, rep, 3, seed+211)
	col = tcnvfMixRGB(col, dustFade, tcnvfClamp01(macroWear*wear*0.40))

	// Deeply shadow the open pinholes between crossing threads.
	col = tcnvfMixRGB(col, pinholeCol, pinhole*0.92)

	// Very high rough fuzzy texture.
	roughness := 0.89 + (1.0-baseH)*0.05 + fuzz*0.04 + wear*0.03
	return tcnvfSample{
		albedo:    col,
		height:    tcnvfClamp01(height),
		roughness: tcnvfClamp01(roughness),
		creviceAO: tcnvfClamp01(creviceAO),
	}
}

// tcnvfApplyTint recolors a fabric sample toward tintRGB while preserving
// weave shading, yarn-to-yarn contrast, and crevice luminance structure.
func tcnvfApplyTint(base, tint tcnvfRGB, strength float64) tcnvfRGB {
	baseLum := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLum := 0.2126*tint.r + 0.7152*tint.g + 0.0722*tint.b
	// Normalize relative luminance modulation around a reference midtone so highlights
	// and weave shadows remain vivid even for dark or bright tints.
	scale := 0.45 + 1.10*tcnvfClamp01(baseLum)
	if tintLum < 0.05 {
		scale = 0.65 + 0.70*tcnvfClamp01(baseLum)
	}
	recolored := tcnvfRGB{
		r: tcnvfClamp01(tint.r * scale),
		g: tcnvfClamp01(tint.g * scale),
		b: tcnvfClamp01(tint.b * scale),
	}
	return tcnvfMixRGB(base, recolored, strength)
}

func tcnvfSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		iL := img.PixOffset(0, y)
		iR := img.PixOffset(w-1, y)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[iL+c])-float64(img.Pix[iR+c])) / 255.0
			count++
		}
	}
	for x := 0; x < w; x++ {
		iT := img.PixOffset(x, 0)
		iB := img.PixOffset(x, h-1)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[iT+c])-float64(img.Pix[iB+c])) / 255.0
			count++
		}
	}
	return sum / float64(count)
}

func tcnvfHash2(ix, iy int, seed uint64) uint64 {
	x := uint64(int64(ix))*0x9e3779b97f4a7c15 ^ uint64(int64(iy))*0xbf58476d1ce4e5b9 ^ seed*0x94d049bb133111eb
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return x
}

func tcnvfHashFloat(ix, iy int, seed uint64) float64 {
	return float64(tcnvfHash2(ix, iy, seed)>>11) * (1.0 / float64(uint64(1)<<53))
}

func tcnvfPeriodicValueNoise(u, v float64, freqX, freqY int, seed uint64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	px := tcnvfWrap01(u) * float64(freqX)
	py := tcnvfWrap01(v) * float64(freqY)
	ix0 := int(math.Floor(px)) % freqX
	iy0 := int(math.Floor(py)) % freqY
	ix1 := (ix0 + 1) % freqX
	iy1 := (iy0 + 1) % freqY

	tx := px - math.Floor(px)
	ty := py - math.Floor(py)
	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	v00 := tcnvfHashFloat(ix0, iy0, seed)
	v10 := tcnvfHashFloat(ix1, iy0, seed)
	v01 := tcnvfHashFloat(ix0, iy1, seed)
	v11 := tcnvfHashFloat(ix1, iy1, seed)

	a := v00 + (v10-v00)*sx
	b := v01 + (v11-v01)*sx
	return a + (b-a)*sy
}

func tcnvfPeriodicFBM(u, v float64, baseFreqX, baseFreqY, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 1.0
	fx, fy := baseFreqX, baseFreqY
	for i := 0; i < octaves; i++ {
		sum += amp * tcnvfPeriodicValueNoise(u, v, fx, fy, seed+uint64(i)*97)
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

func tcnvfPeriodicRidged(u, v float64, baseFreqX, baseFreqY, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 1.0
	fx, fy := baseFreqX, baseFreqY
	for i := 0; i < octaves; i++ {
		n := tcnvfPeriodicValueNoise(u, v, fx, fy, seed+uint64(i)*131)
		ridge := 1.0 - math.Abs(2.0*n-1.0)
		ridge *= ridge
		sum += amp * ridge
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

func tcnvfWrap01(x float64) float64 {
	w := x - math.Floor(x)
	if w >= 1.0 {
		return 0.0
	}
	return w
}

func tcnvfClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tcnvfLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcnvfSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcnvfClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tcnvfMixRGB(a, b tcnvfRGB, t float64) tcnvfRGB {
	t = tcnvfClamp01(t)
	return tcnvfRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcnvfScaleRGB(c tcnvfRGB, s float64) tcnvfRGB {
	return tcnvfRGB{
		r: tcnvfClamp01(c.r * s),
		g: tcnvfClamp01(c.g * s),
		b: tcnvfClamp01(c.b * s),
	}
}

func tcnvfToByte(v float64) uint8 {
	v = tcnvfClamp01(v)
	return uint8(math.Round(v * 255.0))
}
