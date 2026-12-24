package texpi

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
	tpnbkDefaultStyle  = "ponderosa"
	tpnbkDefaultSize   = 512
	tpnbkMinSize       = 16
	tpnbkMaxSize       = 4096
	tpnbkDefaultRepeat = 4
	tpnbkMinRepeat     = 1
	tpnbkMaxRepeat     = 16
	tpnbkDefaultWear   = 0.30
	tpnbkDefaultSeed   = int64(42)
)

var tpnbkValidStyles = []string{"ponderosa", "redwood", "charred"}

var TexpinebarkCommand = &clikit.Command{
	Name:    "texpinebark",
	Summary: "Synthesize seamless procedural ponderosa pine, redwood fibrous, and wildfire-charred conifer bark PBR textures",
	Define:  tpnbkDefine,
}

type tpnbkRGB struct {
	r, g, b float64
}

type tpnbkOptions struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tpnbkRGB
	Wear    float64
	Seed    int64
}

type tpnbkOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tpnbkMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.Gray
	ao               *image.Gray
	height           *image.Gray
	meanLuminance    float64
	meanRoughness    float64
	meanAO           float64
	seamlessEdgeDiff float64
}

type tpnbkResult struct {
	clikit.Result
	OutPrefix        string  `json:"outPrefix"`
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
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

func tpnbkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", tpnbkDefaultStyle, "conifer bark `style` ("+strings.Join(tpnbkValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, tpnbkDefaultSize, tpnbkMinSize, tpnbkMaxSize)
	fs.IntVar(&repeat, "repeat", tpnbkDefaultRepeat, fmt.Sprintf("periodic bark plate or ridge `repeat` frequency (%d..%d)", tpnbkMinRepeat, tpnbkMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RGB` or #RRGGBB hex tint applied to bark albedo")
	fs.Float64Var(&wear, "wear", tpnbkDefaultWear, "bark weathering, flaking, moss, or ash `wear` factor (0..1)")
	fs.Int64Var(&seed, "seed", tpnbkDefaultSeed, "deterministic integer `seed` for bark plates and fissures")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex pinebark takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex pinebark requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tpnbkIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tpnbkValidStyles, ", "), style)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tpnbkMinRepeat || repeat > tpnbkMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tpnbkMinRepeat, tpnbkMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		tint = strings.TrimSpace(tint)
		var tintRGB tpnbkRGB
		hasTint := false
		if tint != "" {
			parsed, norm, err := tpnbkParseHexTint(tint)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			tintRGB = parsed
			tint = norm
			hasTint = true
		}

		opts := tpnbkOptions{
			Style:   style,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Tint:    tint,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tpnbkSynthesize(opts)
		paths := tpnbkResolvePaths(outPrefix)

		if err := tpnbkWritePNG(paths.albedo, maps.albedo); err != nil {
			return err
		}
		if err := tpnbkWritePNG(paths.normal, maps.normal); err != nil {
			return err
		}
		if err := tpnbkWritePNG(paths.roughness, maps.roughness); err != nil {
			return err
		}
		if err := tpnbkWritePNG(paths.ao, maps.ao); err != nil {
			return err
		}
		if err := tpnbkWritePNG(paths.height, maps.height); err != nil {
			return err
		}

		doc := tpnbkResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texpinebark"},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Style:            opts.Style,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             tpnbkRound4(opts.Wear),
			Seed:             opts.Seed,
			MeanLuminance:    tpnbkRound4(maps.meanLuminance),
			MeanRoughness:    tpnbkRound4(maps.meanRoughness),
			MeanAO:           tpnbkRound4(maps.meanAO),
			SeamlessEdgeDiff: tpnbkRound4(maps.seamlessEdgeDiff),
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				doc.MeanLuminance, doc.MeanRoughness, doc.MeanAO, doc.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tpnbkIsValidStyle(s string) bool {
	for _, v := range tpnbkValidStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tpnbkParseHexTint(raw string) (tpnbkRGB, string, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return tpnbkRGB{}, "", fmt.Errorf("expected #RGB or #RRGGBB, got %q", raw)
	}
	val, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tpnbkRGB{}, "", fmt.Errorf("invalid hex color %q", raw)
	}
	r := float64((val>>16)&0xff) / 255.0
	g := float64((val>>8)&0xff) / 255.0
	b := float64(val&0xff) / 255.0
	return tpnbkRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(s), nil
}

func tpnbkResolvePaths(outPrefix string) tpnbkOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tpnbkOutputPaths{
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
	return tpnbkOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tpnbkSynthesize(opts tpnbkOptions) tpnbkMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	heights := make([]float64, total)
	albedoBuf := make([]tpnbkRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	switch opts.Style {
	case "redwood":
		tpnbkSynthesizeRedwood(opts, heights, albedoBuf, roughBuf, cavityBuf)
	case "charred":
		tpnbkSynthesizeCharred(opts, heights, albedoBuf, roughBuf, cavityBuf)
	default:
		tpnbkSynthesizePonderosa(opts, heights, albedoBuf, roughBuf, cavityBuf)
	}

	if opts.HasTint {
		for i := 0; i < total; i++ {
			c := albedoBuf[i]
			// Blend natural bark color with tinted multiplication to preserve fissure contrast.
			tinted := tpnbkRGB{
				r: c.r * (0.35 + 0.95*opts.TintRGB.r),
				g: c.g * (0.35 + 0.95*opts.TintRGB.g),
				b: c.b * (0.35 + 0.95*opts.TintRGB.b),
			}
			albedoBuf[i] = tpnbkLerpRGB(c, tinted, 0.72)
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	aoImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	normalStrength := 3.6
	switch opts.Style {
	case "redwood":
		normalStrength = 4.0
	case "charred":
		normalStrength = 4.6
	}
	// Each axis spans one tile, so the slope along it scales with that side.
	gradScaleX := max(normalStrength*(float64(w)/512.0), 1.1)
	gradScaleY := max(normalStrength*(float64(h)/512.0), 1.1)

	var sumLuma, sumRough, sumAO float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		ym2 := (y - 2 + h) % h
		yp2 := (y + 2) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			xm2 := (x - 2 + w) % w
			xp2 := (x + 2) % w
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

			// Wrapped Sobel gradient for strictly seamless tangent-space normals.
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
				R: tpnbkToByte(nx*0.5 + 0.5),
				G: tpnbkToByte(ny*0.5 + 0.5),
				B: tpnbkToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Multi-scale wrapped crevice AO combining local height depression with structural cavity.
			nearMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			wideMean := (heights[ym2*w+x] + heights[yp2*w+x] + heights[y*w+xm2] + heights[y*w+xp2]) * 0.25
			crevice := tpnbkClamp01((nearMean-hC)*2.8) + tpnbkClamp01((wideMean-hC)*1.8)*0.5
			aoVal := tpnbkClamp01(1.0 - cavityBuf[idx]*0.66 - crevice*0.26)
			aoImg.SetGray(x, y, color.Gray{Y: tpnbkToByte(aoVal)})
			sumAO += aoVal

			heightImg.SetGray(x, y, color.Gray{Y: tpnbkToByte(tpnbkClamp01(hC))})

			rVal := tpnbkClamp01(roughBuf[idx])
			roughImg.SetGray(x, y, color.Gray{Y: tpnbkToByte(rVal)})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tpnbkClamp01(c.r)
			gC := tpnbkClamp01(c.g)
			bC := tpnbkClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tpnbkToByte(rC),
				G: tpnbkToByte(gC),
				B: tpnbkToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	invTotal := 1.0 / float64(total)
	return tpnbkMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		ao:               aoImg,
		height:           heightImg,
		meanLuminance:    sumLuma * invTotal,
		meanRoughness:    sumRough * invTotal,
		meanAO:           sumAO * invTotal,
		seamlessEdgeDiff: tpnbkSeamlessEdgeDiff(albedoImg),
	}
}

// tpnbkSynthesizePonderosa generates classic Western Ponderosa / Scots pine
// jigsaw-puzzle vertical bark plates with warm cinnamon-ochre scaly flakes and
// deep dark-umber vertical furrows.
func tpnbkSynthesizePonderosa(
	opts tpnbkOptions,
	heights []float64,
	albedoBuf []tpnbkRGB,
	roughBuf, cavityBuf []float64,
) {
	width, height := opts.Width, opts.Height
	rep := opts.Repeat
	seed := uint64(opts.Seed)

	plateCinnamon := tpnbkRGB{0.58, 0.34, 0.19}
	plateOchre := tpnbkRGB{0.70, 0.46, 0.26}
	plateRedBrown := tpnbkRGB{0.44, 0.23, 0.14}
	furrowUmber := tpnbkRGB{0.11, 0.075, 0.055}
	flakeEdge := tpnbkRGB{0.77, 0.56, 0.34}
	lichenGray := tpnbkRGB{0.54, 0.53, 0.45}

	platePX := rep * 2
	platePY := rep
	scalePX := rep * 4
	scalePY := rep * 2

	for y := 0; y < height; y++ {
		v := (float64(y) + 0.5) / float64(height)
		for x := 0; x < width; x++ {
			u := (float64(x) + 0.5) / float64(width)

			// Domain warp preserves strict 1.0 periodicity while breaking straight grid lines.
			warpU := (tpnbkPeriodicFBM(u, v, rep*2, rep, 3, seed^0x11a1) - 0.5) * 0.11
			warpV := (tpnbkPeriodicFBM(u, v, rep*2, rep*2, 3, seed^0x22b2) - 0.5) * 0.08
			wu := tpnbkWrap01(u + warpU)
			wv := tpnbkWrap01(v + warpV)

			// Primary interlocking vertical bark plates.
			_, _, edgeDist, cellHash := tpnbkPeriodicVoronoi(wu, wv, platePX, platePY, 0.82, seed^0x33c3)

			// Secondary jigsaw flake sub-plates layered on top of main plates.
			_, _, subEdge, subHash := tpnbkPeriodicVoronoi(wu, wv, scalePX, scalePY, 0.78, seed^0x44d4)

			// Vertical furrow width modulation so furrows vary naturally in breadth.
			furrowMod := tpnbkPeriodicFBM(u, v, rep*3, rep*2, 3, seed^0x55e5)
			furrowWidth := 0.08 + 0.10*furrowMod + 0.05*opts.Wear
			plateMask := tpnbkSmoothstep(furrowWidth*0.45, furrowWidth*1.75, edgeDist)

			// Stepped terraced flake profile inside each plate.
			plateElev := 0.72 + 0.28*cellHash
			subFlake := tpnbkSmoothstep(0.03, 0.14, subEdge)
			flakeStep := (0.65 + 0.35*subHash) * subFlake

			// Fine layered paper-thin bark striations running slightly tilted vertically.
			fineGrain := tpnbkPeriodicFBM(u, v, rep*6, rep*2, 3, seed^0x66f6)
			microPore := tpnbkPeriodicNoise(u, v, rep*10, rep*5, seed^0x7707)

			h := 0.08 + 0.62*plateMask*plateElev + 0.18*plateMask*flakeStep + 0.08*(fineGrain-0.5)*plateMask + 0.04*(microPore-0.5)
			// Carve sharp secondary fissure cracks inside deep furrows.
			furrowCrack := (1.0 - plateMask) * (0.5 + 0.5*tpnbkPeriodicNoise(u, v, rep*8, rep*3, seed^0x8818))
			h = tpnbkClamp01(h - 0.08*furrowCrack)

			// Color composition: warm cinnamon/ochre jigsaw plates over dark umber furrows.
			plateTone := tpnbkLerpRGB(plateRedBrown, plateCinnamon, cellHash)
			plateTone = tpnbkLerpRGB(plateTone, plateOchre, tpnbkClamp01(subHash*0.7+0.3*fineGrain))

			// Brighter scaly flake rims near sub-plate peel lines.
			peelRim := plateMask * tpnbkSmoothstep(0.04, 0.11, subEdge) * (1.0 - tpnbkSmoothstep(0.11, 0.24, subEdge))
			plateTone = tpnbkLerpRGB(plateTone, flakeEdge, peelRim*(0.32+0.30*opts.Wear))

			// Weathered pale gray-olive crust on exposed high plate edges when wear > 0.
			weatherPatch := tpnbkSmoothstep(0.58-0.25*opts.Wear, 0.82-0.15*opts.Wear, tpnbkPeriodicFBM(u, v, rep*4, rep*3, 3, seed^0x9929))
			plateTone = tpnbkLerpRGB(plateTone, lichenGray, weatherPatch*plateMask*opts.Wear*0.42)

			col := tpnbkLerpRGB(furrowUmber, plateTone, tpnbkSmoothstep(0.08, 0.85, plateMask))

			// Roughness: deep furrows stay very matte; exposed flake faces slightly lower.
			rough := 0.74 + 0.14*(1.0-plateMask) + 0.07*(1.0-fineGrain) + 0.04*opts.Wear - 0.05*peelRim
			cavity := tpnbkClamp01((1.0-plateMask)*0.92 + (1.0-subFlake)*plateMask*0.32)

			idx := y*width + x
			heights[idx] = h
			albedoBuf[idx] = col
			roughBuf[idx] = tpnbkClamp01(rough)
			cavityBuf[idx] = cavity
		}
	}
}

// tpnbkSynthesizeRedwood generates ancient giant sequoia / coast redwood deeply
// fluted vertical fibrous bark ridges with shredded rust-terracotta strands and
// moss-flecked troughs.
func tpnbkSynthesizeRedwood(
	opts tpnbkOptions,
	heights []float64,
	albedoBuf []tpnbkRGB,
	roughBuf, cavityBuf []float64,
) {
	width, height := opts.Width, opts.Height
	rep := opts.Repeat
	seed := uint64(opts.Seed)

	rustRidge := tpnbkRGB{0.52, 0.21, 0.13}
	terracottaStrand := tpnbkRGB{0.64, 0.31, 0.19}
	deepMahogany := tpnbkRGB{0.26, 0.10, 0.07}
	troughShadow := tpnbkRGB{0.10, 0.06, 0.045}
	frayedTan := tpnbkRGB{0.68, 0.45, 0.30}
	mossOlive := tpnbkRGB{0.21, 0.30, 0.13}
	mossBright := tpnbkRGB{0.31, 0.42, 0.18}

	fluteFreq := rep * 4
	strandPX := rep * 14
	strandPY := rep * 2

	for y := 0; y < height; y++ {
		v := (float64(y) + 0.5) / float64(height)
		for x := 0; x < width; x++ {
			u := (float64(x) + 0.5) / float64(width)

			// Gentle organic vertical meandering of fluted ridges (periodic).
			meander := (tpnbkPeriodicFBM(u, v, rep*2, rep, 3, seed^0xa11a) - 0.5) * 0.10
			wu := tpnbkWrap01(u + meander)

			// Deep fluted vertical ridges using braided periodic ridge wave + anisotropic Voronoi.
			phase := 2.0 * math.Pi * float64(fluteFreq) * wu
			fluteWave := 0.5 + 0.5*math.Cos(phase+1.4*(tpnbkPeriodicFBM(u, v, rep*2, rep*2, 2, seed^0xb22b)-0.5))
			_, _, ridgeEdge, ridgeHash := tpnbkPeriodicVoronoi(wu, v, rep*4, rep, 0.68, seed^0xc33c)
			ridgeProfile := tpnbkClamp01(0.55*math.Pow(fluteWave, 0.72) + 0.45*tpnbkSmoothstep(0.05, 0.38, ridgeEdge))

			// Shredded vertical fibrous strands running continuously along V.
			coarseFiber := tpnbkPeriodicFBM(wu, v, strandPX, strandPY, 4, seed^0xd44d)
			fineFiber := tpnbkPeriodicFBM(wu, v, rep*28, rep*4, 3, seed^0xe55e)
			fiberRidge := math.Abs(coarseFiber*2.0 - 1.0)
			fiberRidge = 1.0 - fiberRidge

			h := 0.06 + 0.58*ridgeProfile*(0.80+0.20*ridgeHash) + 0.22*fiberRidge*ridgeProfile + 0.10*(fineFiber-0.5) + 0.04*(coarseFiber-0.5)
			h = tpnbkClamp01(h)

			// Albedo: rich terracotta/rust fibrous ridges, deep mahogany troughs, moss flecks in valleys.
			col := tpnbkLerpRGB(deepMahogany, rustRidge, tpnbkClamp01(ridgeProfile*0.85+0.15*ridgeHash))
			col = tpnbkLerpRGB(col, terracottaStrand, tpnbkClamp01(fiberRidge*ridgeProfile*0.75))
			col = tpnbkLerpRGB(troughShadow, col, tpnbkSmoothstep(0.06, 0.42, ridgeProfile))

			// Frayed dry outer strand highlights controlled by wear.
			frayMask := tpnbkSmoothstep(0.62, 0.90, fiberRidge*ridgeProfile) * (0.28 + 0.45*opts.Wear)
			col = tpnbkLerpRGB(col, frayedTan, frayMask)

			// Forest moss flecks nestled inside damp troughs.
			mossNoise := tpnbkPeriodicFBM(u, v, rep*6, rep*5, 3, seed^0xf66f)
			troughMask := 1.0 - tpnbkSmoothstep(0.18, 0.58, ridgeProfile)
			mossMask := troughMask * tpnbkSmoothstep(0.58-0.30*opts.Wear, 0.80-0.22*opts.Wear, mossNoise) * (0.25 + 0.75*opts.Wear)
			mossCol := tpnbkLerpRGB(mossOlive, mossBright, fineFiber)
			col = tpnbkLerpRGB(col, mossCol, tpnbkClamp01(mossMask))

			rough := 0.80 + 0.13*(1.0-ridgeProfile) + 0.06*(1.0-fiberRidge) + 0.04*mossMask
			cavity := tpnbkClamp01((1.0-ridgeProfile)*0.88 + (1.0-fiberRidge)*0.22)

			idx := y*width + x
			heights[idx] = h
			albedoBuf[idx] = col
			roughBuf[idx] = tpnbkClamp01(rough)
			cavityBuf[idx] = cavity
		}
	}
}

// tpnbkSynthesizeCharred generates wildfire-scorched blackened pine bark with
// alligator-cracked charcoal plates, deep ash fissures, and subtle ember-gray
// weathered highlights.
func tpnbkSynthesizeCharred(
	opts tpnbkOptions,
	heights []float64,
	albedoBuf []tpnbkRGB,
	roughBuf, cavityBuf []float64,
) {
	width, height := opts.Width, opts.Height
	rep := opts.Repeat
	seed := uint64(opts.Seed)

	charDeep := tpnbkRGB{0.035, 0.035, 0.038}
	charBlock := tpnbkRGB{0.085, 0.085, 0.092}
	charSheen := tpnbkRGB{0.17, 0.175, 0.185}
	ashFissure := tpnbkRGB{0.25, 0.24, 0.23}
	emberGray := tpnbkRGB{0.34, 0.32, 0.30}
	scorchedBrown := tpnbkRGB{0.16, 0.10, 0.07}

	macroPX := rep * 2
	macroPY := rep
	checkPX := rep * 4
	checkPY := rep * 4

	for y := 0; y < height; y++ {
		v := (float64(y) + 0.5) / float64(height)
		for x := 0; x < width; x++ {
			u := (float64(x) + 0.5) / float64(width)

			warpU := (tpnbkPeriodicFBM(u, v, rep*2, rep*2, 3, seed^0x1357) - 0.5) * 0.07
			warpV := (tpnbkPeriodicFBM(u, v, rep*2, rep*2, 3, seed^0x2468) - 0.5) * 0.07
			wu := tpnbkWrap01(u + warpU)
			wv := tpnbkWrap01(v + warpV)

			// Macro pine bark furrows that survived the fire.
			_, _, macroEdge, macroHash := tpnbkPeriodicVoronoi(wu, wv, macroPX, macroPY, 0.80, seed^0x3579)
			macroPlate := tpnbkSmoothstep(0.05, 0.16, macroEdge)

			// Polygonal alligator-skin thermal shrinkage cracks across carbonized plates.
			_, _, checkEdge, checkHash := tpnbkPeriodicVoronoi(wu, wv, checkPX, checkPY, 0.72, seed^0x468a)
			crackWidth := 0.045 + 0.055*opts.Wear
			charBlockMask := tpnbkSmoothstep(crackWidth*0.5, crackWidth*1.6, checkEdge)

			combinedMask := macroPlate * charBlockMask

			// Crisp faceted carbon block tops with subtle micro-blistering.
			blister := tpnbkPeriodicFBM(u, v, rep*6, rep*6, 3, seed^0x579b)
			microChar := tpnbkPeriodicNoise(u, v, rep*10, rep*10, seed^0x68ac)
			blockElev := 0.70 + 0.30*checkHash

			h := 0.05 + 0.66*combinedMask*blockElev + 0.14*macroPlate*(0.6+0.4*macroHash)*0.4 + 0.09*(blister-0.5)*combinedMask + 0.04*(microChar-0.5)
			h = tpnbkClamp01(h)

			// Color: deep blackened charcoal blocks, powdery ash inside cracks, weathered gray edges.
			col := tpnbkLerpRGB(charDeep, charBlock, tpnbkClamp01(0.35+0.65*checkHash))

			// Slight vitrified graphite-gray highlight along raised alligator-crack rims.
			rimMask := combinedMask * tpnbkSmoothstep(crackWidth*1.2, crackWidth*2.4, checkEdge) * (1.0 - tpnbkSmoothstep(crackWidth*2.4, crackWidth*4.2, checkEdge))
			col = tpnbkLerpRGB(col, charSheen, rimMask*0.55)

			// Subtle residual scorched umber tint in protected mid-plate areas when wear is low.
			scorchTrace := tpnbkSmoothstep(0.60, 0.85, tpnbkPeriodicFBM(u, v, rep*3, rep*2, 2, seed^0x79bd))
			col = tpnbkLerpRGB(col, scorchedBrown, scorchTrace*combinedMask*(1.0-0.65*opts.Wear)*0.32)

			// Weathered ember-gray dust on exposed charcoal crowns.
			dustMask := combinedMask * tpnbkSmoothstep(0.55-0.22*opts.Wear, 0.85-0.15*opts.Wear, blister) * opts.Wear * 0.52
			col = tpnbkLerpRGB(col, emberGray, dustMask)

			// Ash settles in deep thermal fissures.
			fissureMask := 1.0 - combinedMask
			ashAmount := fissureMask * (0.18 + 0.58*opts.Wear) * (0.55 + 0.45*microChar)
			col = tpnbkLerpRGB(col, ashFissure, tpnbkClamp01(ashAmount))
			// Deepest shadow floor of cracks stays dark charcoal-ash.
			deepFloor := (1.0 - macroPlate) * (1.0 - 0.5*opts.Wear)
			col = tpnbkLerpRGB(col, charDeep, deepFloor*0.55)

			// Vitrified charcoal tops have slightly lower roughness; ash fissures are very matte.
			rough := 0.66 + 0.28*fissureMask + 0.08*dustMask + 0.05*(1.0-blister) - 0.06*rimMask
			cavity := tpnbkClamp01(fissureMask*0.92 + (1.0-macroPlate)*0.25)

			idx := y*width + x
			heights[idx] = h
			albedoBuf[idx] = col
			roughBuf[idx] = tpnbkClamp01(rough)
			cavityBuf[idx] = cavity
		}
	}
}

func tpnbkPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2, edgeDist, cellHash float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	gx := u * float64(px)
	gy := v * float64(py)
	ix0 := int(math.Floor(gx))
	iy0 := int(math.Floor(gy))
	fx := gx - float64(ix0)
	fy := gy - float64(iy0)

	f1 = 1e9
	f2 = 1e9

	for dy := -1; dy <= 1; dy++ {
		cy := tpnbkMod(iy0+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := tpnbkMod(ix0+dx, px)
			rx, ry := tpnbkHash2Vec(cx, cy, seed)
			ox := float64(dx) + 0.5 + (rx-0.5)*jitter - fx
			oy := float64(dy) + 0.5 + (ry-0.5)*jitter - fy
			d := math.Hypot(ox, oy)
			if d < f1 {
				f2 = f1
				f1 = d
				cellHash = tpnbkHash2(cx, cy, seed^0x517cc1b727220a95)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	edgeDist = f2 - f1
	return f1, f2, edgeDist, cellHash
}

func tpnbkPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	curPX := px
	curPY := py
	for i := 0; i < octaves; i++ {
		sum += amp * tpnbkPeriodicNoise(u, v, curPX, curPY, seed+uint64(i)*0x9e3779b97f4a7c15)
		ampSum += amp
		amp *= 0.5
		curPX *= 2
		curPY *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tpnbkPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	x0 := tpnbkMod(ix, px)
	y0 := tpnbkMod(iy, py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - float64(ix)
	fy := y - float64(iy)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := tpnbkHash2(x0, y0, seed)
	n10 := tpnbkHash2(x1, y0, seed)
	n01 := tpnbkHash2(x0, y1, seed)
	n11 := tpnbkHash2(x1, y1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tpnbkHash64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func tpnbkHash2(ix, iy int, seed uint64) float64 {
	h := tpnbkHash64(uint64(ix)*0x9e3779b185ebca87 ^ uint64(iy)*0xc2b2ae3d27d4eb4f ^ seed)
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tpnbkHash2Vec(ix, iy int, seed uint64) (float64, float64) {
	h1 := tpnbkHash64(uint64(ix)*0x9e3779b185ebca87 ^ uint64(iy)*0xc2b2ae3d27d4eb4f ^ seed)
	h2 := tpnbkHash64(h1 ^ 0x165667b19e3779f9)
	const scale = 1.0 / (1 << 53)
	return float64(h1>>11) * scale, float64(h2>>11) * scale
}

func tpnbkMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tpnbkWrap01(v float64) float64 {
	v = v - math.Floor(v)
	if v < 0 {
		v += 1
	}
	return v
}

func tpnbkClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tpnbkSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tpnbkClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tpnbkLerpRGB(a, b tpnbkRGB, t float64) tpnbkRGB {
	t = tpnbkClamp01(t)
	return tpnbkRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tpnbkToByte(v float64) uint8 {
	v = tpnbkClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tpnbkRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}

func tpnbkSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		sum += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
		count++
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
		count++
	}
	return sum / float64(count)
}

func tpnbkWritePNG(path string, img image.Image) error {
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
