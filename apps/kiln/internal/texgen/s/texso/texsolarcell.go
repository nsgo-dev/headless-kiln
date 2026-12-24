package texso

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
	tslrcDefaultStyle  = "mono"
	tslrcDefaultSize   = 512
	tslrcMinSize       = 16
	tslrcMaxSize       = 4096
	tslrcDefaultRepeat = 4
	tslrcMinRepeat     = 1
	tslrcMaxRepeat     = 32
	tslrcDefaultWear   = 0.15
	tslrcMinWear       = 0.0
	tslrcMaxWear       = 1.0
	tslrcDefaultSeed   = int64(42)
)

var tslrcStyles = []string{"mono", "satellite", "thinfilm"}

var TexsolarcellCommand = &clikit.Command{
	Name:    "texsolarcell",
	Summary: "Synthesize seamless procedural photovoltaic solar panel PBR textures (mono, satellite, thinfilm)",
	Define:  tslrcDefine,
}

type tslrcRGB struct {
	r, g, b float64
}

type tslrcConfig struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tslrcRGB
	Wear    float64
	Seed    int64
}

type tslrcOutputs struct {
	Albedo    string `json:"albedo"`
	Normal    string `json:"normal"`
	Roughness string `json:"roughness"`
	AO        string `json:"ao"`
	Height    string `json:"height"`
}

type tslrcReport struct {
	Out              string       `json:"out"`
	Style            string       `json:"style"`
	Size             int          `json:"size,omitempty"`
	Resolution       [2]int       `json:"resolution"`
	Repeat           int          `json:"repeat"`
	Tint             string       `json:"tint,omitempty"`
	Wear             float64      `json:"wear"`
	Seed             int64        `json:"seed"`
	Maps             tslrcOutputs `json:"maps"`
	MeanLuminance    float64      `json:"meanLuminance"`
	MeanRoughness    float64      `json:"meanRoughness"`
	MeanAO           float64      `json:"meanAO"`
	SeamlessEdgeDiff float64      `json:"seamlessEdgeDiff"`
}

type tslrcResult struct {
	clikit.Result
	tslrcReport
}

type tslrcMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.Gray
	ao        *image.Gray
	height    *image.Gray
	report    tslrcReport
}

type tslrcSample struct {
	albedo tslrcRGB
	height float64
	rough  float64
	ao     float64
	tiltX  float64
	tiltY  float64
}

type tslrcVoronoiHit struct {
	edgeDist float64
	cellHash float64
	tiltX    float64
	tiltY    float64
	hueShift float64
}

func tslrcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out    string
		style  string
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&out, "o", "", "output `directory` (writes albedo/normal/roughness/ao/height PNGs) or .png file prefix (required)")
	fs.StringVar(&style, "style", tslrcDefaultStyle, "photovoltaic solar panel `style` ("+strings.Join(tslrcStyles, ", ")+")")
	size := clikit.SizeVar(fs, tslrcDefaultSize, tslrcMinSize, tslrcMaxSize)
	fs.IntVar(&repeat, "repeat", tslrcDefaultRepeat, fmt.Sprintf("solar cell grid `repeats` per tile (%d..%d)", tslrcMinRepeat, tslrcMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex color tint override for the photovoltaic wafer palette")
	fs.Float64Var(&wear, "wear", tslrcDefaultWear, fmt.Sprintf("surface dust, micro-scratches, and glass hazing `amount` (%g..%g)", tslrcMinWear, tslrcMaxWear))
	fs.Int64Var(&seed, "seed", tslrcDefaultSeed, "deterministic integer `seed` for wafer variation, grain shimmer, and weathering")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex solarcell takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex solarcell requires -o <dir>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tslrcIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tslrcStyles, ", "), style)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tslrcMinRepeat || repeat > tslrcMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tslrcMinRepeat, tslrcMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tslrcMinWear || wear > tslrcMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tslrcMinWear, tslrcMaxWear, wear)
		}

		var (
			hasTint bool
			tintRGB tslrcRGB
			normHex string
		)
		if tintTrim := strings.TrimSpace(tint); tintTrim != "" {
			parsed, hexStr, err := tslrcParseHexColor(tintTrim)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = parsed
			normHex = hexStr
		}

		cfg := tslrcConfig{
			Style:   style,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Tint:    normHex,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		report, err := tslrcGenerateFiles(out, cfg)
		if err != nil {
			return err
		}

		doc := tslrcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texsolarcell"},
			tslrcReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Out, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness,
				report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tslrcIsValidStyle(s string) bool {
	for _, v := range tslrcStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tslrcParseHexColor(s string) (tslrcRGB, string, error) {
	clean := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(clean) != 6 {
		return tslrcRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	val, err := strconv.ParseUint(clean, 16, 32)
	if err != nil {
		return tslrcRGB{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((val>>16)&0xFF) / 255.0
	g := float64((val>>8)&0xFF) / 255.0
	b := float64(val&0xFF) / 255.0
	return tslrcRGB{r: r, g: g, b: b}, "#" + strings.ToLower(clean), nil
}

func tslrcResolveOutputs(out string) tslrcOutputs {
	lower := strings.ToLower(out)
	if strings.HasSuffix(lower, ".png") {
		stem := out[:len(out)-4]
		return tslrcOutputs{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			AO:        stem + "_ao.png",
			Height:    stem + "_height.png",
		}
	}
	return tslrcOutputs{
		Albedo:    filepath.Join(out, "albedo.png"),
		Normal:    filepath.Join(out, "normal.png"),
		Roughness: filepath.Join(out, "roughness.png"),
		AO:        filepath.Join(out, "ao.png"),
		Height:    filepath.Join(out, "height.png"),
	}
}

func tslrcGenerateFiles(out string, cfg tslrcConfig) (tslrcReport, error) {
	maps := tslrcSynthesize(cfg)
	paths := tslrcResolveOutputs(out)

	toWrite := []struct {
		path string
		img  image.Image
	}{
		{paths.Albedo, maps.albedo},
		{paths.Normal, maps.normal},
		{paths.Roughness, maps.roughness},
		{paths.AO, maps.ao},
		{paths.Height, maps.height},
	}
	for _, item := range toWrite {
		if err := tslrcWritePNG(item.path, item.img); err != nil {
			return tslrcReport{}, err
		}
	}

	maps.report.Out = out
	maps.report.Maps = paths
	return maps.report, nil
}

func tslrcSynthesize(cfg tslrcConfig) tslrcMaps {
	w, h := cfg.Width, cfg.Height
	total := w * h
	seedU := uint64(cfg.Seed) ^ 0x6a09e667f3bcc908

	heights := make([]float64, total)
	tiltXBuf := make([]float64, total)
	tiltYBuf := make([]float64, total)
	albedoBuf := make([]tslrcRGB, total)
	roughBuf := make([]float64, total)
	aoBuf := make([]float64, total)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			var s tslrcSample
			switch cfg.Style {
			case "satellite":
				s = tslrcEvalSatellite(u, v, cfg, seedU)
			case "thinfilm":
				s = tslrcEvalThinFilm(u, v, cfg, seedU)
			default:
				s = tslrcEvalMono(u, v, cfg, seedU)
			}

			idx := y*w + x
			heights[idx] = tslrcClamp01(s.height)
			tiltXBuf[idx] = s.tiltX
			tiltYBuf[idx] = s.tiltY
			albedoBuf[idx] = s.albedo
			roughBuf[idx] = tslrcClamp01(s.rough)
			aoBuf[idx] = tslrcClamp01(s.ao)
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	aoImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	normalStrength := 2.4
	switch cfg.Style {
	case "satellite":
		normalStrength = 2.8
	case "thinfilm":
		normalStrength = 2.1
	}
	// Each axis spans one tile, so the slope along it scales with that axis's side.
	gradScaleX := min(max(normalStrength*(float64(w)/512.0), 0.70), 4.5)
	gradScaleY := min(max(normalStrength*(float64(h)/512.0), 0.70), 4.5)

	var sumLuma, sumRough, sumAO float64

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

			nx := -dx + tiltXBuf[idx]*0.32
			ny := -dy + tiltYBuf[idx]*0.32
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tslrcToByte(nx*0.5 + 0.5),
				G: tslrcToByte(ny*0.5 + 0.5),
				B: tslrcToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tslrcClamp01((localMean - hC) * 2.2)
			aoVal := tslrcClamp01(aoBuf[idx] - crevice*0.24)
			aoImg.SetGray(x, y, color.Gray{Y: tslrcToByte(aoVal)})
			sumAO += aoVal

			heightImg.SetGray(x, y, color.Gray{Y: tslrcToByte(hC)})

			rVal := tslrcClamp01(roughBuf[idx])
			roughImg.SetGray(x, y, color.Gray{Y: tslrcToByte(rVal)})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tslrcClamp01(c.r)
			gC := tslrcClamp01(c.g)
			bC := tslrcClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tslrcToByte(rC),
				G: tslrcToByte(gC),
				B: tslrcToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	invTotal := 1.0 / float64(total)
	seamDiff := tslrcSeamlessEdgeDiff(albedoImg)

	maps := tslrcMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report: tslrcReport{
			Style:            cfg.Style,
			Resolution:       [2]int{cfg.Width, cfg.Height},
			Repeat:           cfg.Repeat,
			Tint:             cfg.Tint,
			Wear:             cfg.Wear,
			Seed:             cfg.Seed,
			MeanLuminance:    sumLuma * invTotal,
			MeanRoughness:    sumRough * invTotal,
			MeanAO:           sumAO * invTotal,
			SeamlessEdgeDiff: seamDiff,
		},
	}
	if w == h {
		maps.report.Size = w
	}
	return maps
}

// tslrcEvalMono synthesizes deep cobalt-indigo monocrystalline silicon wafers with
// chamfered white-backing diamond corner notches, fine horizontal silver collector
// finger lines, twin vertical busbars, and glossy tempered glass cover roughness.
func tslrcEvalMono(u, v float64, cfg tslrcConfig, seed uint64) tslrcSample {
	rep := cfg.Repeat
	repF := float64(rep)
	gu := u * repF
	gv := v * repF
	cx := int(math.Floor(gu)) % rep
	cy := int(math.Floor(gv)) % rep
	lx := (gu - math.Floor(gu)) - 0.5 // [-0.5, 0.5]
	ly := (gv - math.Floor(gv)) - 0.5 // [-0.5, 0.5]

	cellHash1 := tslrcHash2(uint64(cx), uint64(cy), seed^0x1f123bb5)
	cellHash2 := tslrcHash2(uint64(cx), uint64(cy), seed^0x5c4b9a13)
	cellHash3 := tslrcHash2(uint64(cx), uint64(cy), seed^0x9e3779b9)

	// Monocrystalline wafer SDF: square with 45-degree chamfered corners exposing white Tedlar backing.
	const gapHalf = 0.018
	const halfCell = 0.5 - gapHalf
	const chamfer = 0.145
	boxDist := math.Max(math.Abs(lx), math.Abs(ly)) - halfCell
	chamferDist := (math.Abs(lx) + math.Abs(ly) - (2.0*halfCell - chamfer)) * 0.70710678
	waferSDF := math.Max(boxDist, chamferDist)

	// Periodic glass cover waviness and wear noise.
	wearPeriod := rep * 2
	if wearPeriod < 4 {
		wearPeriod = 4
	}
	glassWave := tslrcPeriodicFBM(u, v, rep*2, 2, seed^0x44a1)
	microTex := tslrcPeriodicFBM(u, v, rep*16, 2, seed^0x88b3)

	// Base cobalt-indigo silicon wafer palette, optionally tinted.
	waferDeep := tslrcRGB{0.035, 0.085, 0.245}
	waferMid := tslrcRGB{0.062, 0.145, 0.365}
	waferSheen := tslrcRGB{0.115, 0.235, 0.510}
	if cfg.HasTint {
		waferDeep = tslrcTintPalette(waferDeep, cfg.TintRGB, 0.78)
		waferMid = tslrcTintPalette(waferMid, cfg.TintRGB, 0.82)
		waferSheen = tslrcTintPalette(waferSheen, cfg.TintRGB, 0.72)
	}

	backsheetCol := tslrcRGB{0.84, 0.86, 0.88}
	silverCol := tslrcRGB{0.76, 0.80, 0.85}
	silverBright := tslrcRGB{0.91, 0.94, 0.97}
	dustCol := tslrcRGB{0.52, 0.50, 0.46}

	// Twin vertical busbar ribbons bridging across the wafer and connecting across cell gaps.
	const busOffset = 0.225
	const busHalfW = 0.019
	busDist := math.Min(math.Abs(lx-busOffset), math.Abs(lx+busOffset))
	busMask := 1.0 - tslrcSmoothstep(busHalfW*0.72, busHalfW*1.12, busDist)
	// Subtle solder-tab cross-ribs along the busbar.
	solderTick := 0.5 + 0.5*math.Sin((ly+0.5)*10.0*2.0*math.Pi)

	var col tslrcRGB
	var h, rough, ao, tiltX, tiltY float64

	if waferSDF > 0.0 {
		// White Tedlar backsheet visible in gaps and diamond chamfer notches.
		pebble := tslrcPeriodicNoise(u, v, rep*24, seed^0x29f1)
		edgeShadow := tslrcSmoothstep(0.0, 0.022, waferSDF)
		col = tslrcScaleRGB(backsheetCol, 0.90+0.10*pebble)
		col = tslrcScaleRGB(col, 0.74+0.26*edgeShadow)
		h = 0.22 + 0.06*edgeShadow + 0.02*pebble
		rough = 0.40 + 0.08*pebble
		ao = 0.56 + 0.28*edgeShadow

		// Busbar interconnect tabs bridge across the narrow horizontal gap between wafers.
		inVerticalGap := math.Abs(ly) > halfCell-0.01 && math.Abs(lx) < halfCell-chamfer*0.5
		if inVerticalGap && busMask > 0.01 {
			tabCol := tslrcLerpRGB(silverCol, silverBright, 0.35+0.25*solderTick)
			col = tslrcLerpRGB(col, tabCol, busMask*0.92)
			h = tslrcLerp(h, 0.46, busMask)
			rough = tslrcLerp(rough, 0.24, busMask)
			ao = tslrcLerp(ao, 0.78, busMask)
		}
	} else {
		// Inside monocrystalline silicon wafer.
		inward := -waferSDF
		bevel := tslrcSmoothstep(0.0, 0.024, inward)

		// Per-cell anti-reflective SiN coating shift + subtle directional crystalline sheen.
		hueDelta := (cellHash1 - 0.5) * 0.055
		toneT := tslrcClamp01(0.35 + 0.45*cellHash2 + 0.20*(lx*0.5+ly*0.4+0.5)*0.6 + (glassWave-0.5)*0.16)
		baseWafer := tslrcLerpRGB(waferDeep, waferMid, toneT)
		sheenT := tslrcClamp01(0.20 + 0.55*math.Pow(0.5+0.5*math.Sin((lx*1.4-ly*1.1+cellHash3)*math.Pi), 2.0))
		baseWafer = tslrcLerpRGB(baseWafer, waferSheen, sheenT*0.32)
		baseWafer = tslrcHueShiftRGB(baseWafer, hueDelta)

		// Subtle micro-etched silicon pyramid texture.
		baseWafer = tslrcScaleRGB(baseWafer, 0.94+0.12*microTex)

		// Fine horizontal silver collector finger lines (20 lines per wafer).
		const fingersPerCell = 20.0
		fingerPhase := (ly + 0.5) * fingersPerCell
		fingerFrac := math.Abs(fingerPhase - math.Floor(fingerPhase) - 0.5)
		fingerEdgeFade := tslrcSmoothstep(0.008, 0.028, inward)
		fingerMask := (1.0 - tslrcSmoothstep(0.032, 0.072, fingerFrac)) * fingerEdgeFade

		// Blend wafer -> collector fingers -> twin vertical busbars.
		col = baseWafer
		h = 0.56 + 0.14*bevel + (glassWave-0.5)*0.02
		rough = 0.09 + 0.04*glassWave + (cellHash3-0.5)*0.02
		ao = 0.84 + 0.14*bevel

		if fingerMask > 0.001 {
			col = tslrcLerpRGB(col, silverCol, fingerMask*0.76)
			h += fingerMask * 0.035
			rough = tslrcLerp(rough, 0.25, fingerMask*0.7)
		}

		if busMask > 0.001 {
			// Metallic ribbon profile across width of busbar.
			ribbonProfile := 1.0 - tslrcClamp01(busDist/busHalfW)
			ribbonCol := tslrcLerpRGB(silverCol, silverBright, 0.35+0.45*ribbonProfile+0.15*solderTick)
			col = tslrcLerpRGB(col, ribbonCol, busMask*0.95)
			h += busMask * (0.09 + 0.02*ribbonProfile)
			rough = tslrcLerp(rough, 0.20+0.06*(1.0-ribbonProfile), busMask)
			ao = tslrcLerp(ao, 0.94, busMask*0.5)
		}

		// Subtle wafer edge dark rim under glass encapsulation.
		col = tslrcScaleRGB(col, 0.82+0.18*bevel)
		tiltX = (cellHash2 - 0.5) * 0.06
		tiltY = (cellHash3 - 0.5) * 0.06
	}

	// Weathering: tempered glass micro-scratches, hazing, and crevice dust accumulation.
	if cfg.Wear > 0.001 {
		dustNoise := tslrcPeriodicFBM(u, v, wearPeriod, 3, seed^0x3c91)
		hazeNoise := tslrcPeriodicFBM(u+0.31, v+0.17, wearPeriod*2, 3, seed^0x71e2)
		scratch := tslrcPeriodicFBM(u*2.0+v*0.5, v*2.0-u*0.5, wearPeriod*3, 2, seed^0xa5c3)

		seamProx := 1.0 - tslrcSmoothstep(-0.04, 0.03, math.Abs(waferSDF))
		dustMask := tslrcClamp01((seamProx*0.65 + dustNoise*0.55) * cfg.Wear)
		scratchMask := tslrcSmoothstep(0.76-cfg.Wear*0.18, 0.92-cfg.Wear*0.08, scratch) * cfg.Wear
		hazeMask := tslrcClamp01(hazeNoise * cfg.Wear * 0.65)

		col = tslrcLerpRGB(col, dustCol, dustMask*0.42)
		col = tslrcLerpRGB(col, tslrcRGB{0.78, 0.82, 0.86}, scratchMask*0.35)
		rough = tslrcClamp01(rough + hazeMask*0.36 + dustMask*0.44 + scratchMask*0.28)
		ao = tslrcClamp01(ao - dustMask*0.18)
		h -= scratchMask * 0.03
	}

	return tslrcSample{
		albedo: col,
		height: h,
		rough:  rough,
		ao:     ao,
		tiltX:  tiltX,
		tiltY:  tiltY,
	}
}

// tslrcEvalSatellite synthesizes a spacecraft multi-junction dark-navy/violet photovoltaic
// array with shimmering gold foil interconnect ribbons, angular polycrystalline shimmer grains,
// and precision aluminum frame dividers.
func tslrcEvalSatellite(u, v float64, cfg tslrcConfig, seed uint64) tslrcSample {
	rep := cfg.Repeat
	repF := float64(rep)

	// Outer module frame at repeat x repeat; each module contains 2 rectangular GaAs sub-cells vertically.
	mu := u * repF
	mv := v * repF
	mx := int(math.Floor(mu)) % rep
	mlx := (mu - math.Floor(mu)) - 0.5 // [-0.5, 0.5]
	mly := (mv - math.Floor(mv)) - 0.5 // [-0.5, 0.5]

	// Precision anodized aluminum structural divider frame around each module.
	const frameHalf = 0.042
	frameDist := math.Max(math.Abs(mlx), math.Abs(mly)) - (0.5 - frameHalf)

	// Sub-cell grid inside module: 1 column x 2 rectangular rows per module.
	subRows := rep * 2
	sv := v * float64(subRows)
	sy := int(math.Floor(sv)) % subRows
	slx := mlx
	sly := (sv - math.Floor(sv)) - 0.5

	cellHash1 := tslrcHash2(uint64(mx), uint64(sy), seed^0x31415926)
	cellHash2 := tslrcHash2(uint64(mx), uint64(sy), seed^0x27182818)
	cellHash3 := tslrcHash2(uint64(mx), uint64(sy), seed^0xabcdef01)

	// Periodic Voronoi polycrystalline shimmer grains.
	grainPeriod := rep * 5
	if grainPeriod < 8 {
		grainPeriod = 8
	}
	vor := tslrcPeriodicVoronoi(u, v, grainPeriod, seed^0x77b4c291)

	// Palettes.
	alumBase := tslrcRGB{0.58, 0.62, 0.67}
	alumBright := tslrcRGB{0.78, 0.82, 0.87}
	alumDark := tslrcRGB{0.22, 0.25, 0.30}
	goldBase := tslrcRGB{0.86, 0.66, 0.18}
	goldBright := tslrcRGB{1.00, 0.87, 0.44}
	goldShadow := tslrcRGB{0.50, 0.34, 0.07}
	kaptonDark := tslrcRGB{0.10, 0.07, 0.04}

	waferDark := tslrcRGB{0.035, 0.048, 0.165}
	waferViolet := tslrcRGB{0.105, 0.072, 0.285}
	waferCyan := tslrcRGB{0.065, 0.145, 0.340}
	if cfg.HasTint {
		waferDark = tslrcTintPalette(waferDark, cfg.TintRGB, 0.76)
		waferViolet = tslrcTintPalette(waferViolet, cfg.TintRGB, 0.80)
		waferCyan = tslrcTintPalette(waferCyan, cfg.TintRGB, 0.72)
	}

	var col tslrcRGB
	var h, rough, ao, tiltX, tiltY float64

	if frameDist >= 0.0 {
		// Precision brushed aerospace aluminum frame divider.
		brush := tslrcPeriodicNoise(u*4.0, v*0.5, rep*8, seed^0x1234)
		bevel := tslrcSmoothstep(0.0, 0.012, frameDist) * (1.0 - tslrcSmoothstep(frameHalf-0.010, frameHalf, frameDist))
		centerGroove := 1.0 - tslrcSmoothstep(0.003, 0.009, math.Abs(frameDist-frameHalf*0.5))

		col = tslrcLerpRGB(alumBase, alumBright, 0.35*bevel+0.25*brush)
		col = tslrcLerpRGB(col, alumDark, centerGroove*0.55)
		h = 0.78 + 0.12*bevel - 0.14*centerGroove
		rough = 0.26 + 0.10*(1.0-bevel) + 0.06*brush
		ao = 0.86 - 0.26*centerGroove

		// Corner alignment fastener pins at frame intersections.
		cornerD := math.Hypot(math.Abs(mlx)-0.478, math.Abs(mly)-0.478)
		if cornerD < 0.018 {
			pin := 1.0 - tslrcSmoothstep(0.010, 0.018, cornerD)
			col = tslrcLerpRGB(col, alumDark, pin*0.55)
			h = tslrcLerp(h, 0.64, pin)
			ao = tslrcLerp(ao, 0.62, pin)
		}
	} else {
		// Inside aluminum frame: Kapton backing + rectangular GaAs cells + gold interconnect ribbons.
		const subGapX = 0.022
		const subGapY = 0.048
		cellHalfX := 0.5 - frameHalf - subGapX
		cellHalfY := 0.5 - subGapY
		const cornerCrop = 0.075
		boxD := math.Max(math.Abs(slx)-cellHalfX, math.Abs(sly)-cellHalfY)
		cropD := (math.Abs(slx) + math.Abs(sly) - (cellHalfX + cellHalfY - cornerCrop)) * 0.70710678
		cellSDF := math.Max(boxD, cropD)

		// Gold foil interconnect ribbons running along the left/right edges and bridging sub-cells.
		const goldRibX = 0.34
		const goldRibHalfW = 0.026
		goldEdgeDist := math.Min(math.Abs(slx-goldRibX), math.Abs(slx+goldRibX))
		goldRibMask := 1.0 - tslrcSmoothstep(goldRibHalfW*0.7, goldRibHalfW*1.1, goldEdgeDist)
		// Central horizontal gold collector bus between sub-cells.
		goldBridgeDist := math.Abs(math.Abs(sly) - (0.5 - subGapY*0.5))
		goldBridgeMask := (1.0 - tslrcSmoothstep(0.018, 0.032, goldBridgeDist)) *
			(1.0 - tslrcSmoothstep(cellHalfX-0.02, cellHalfX+0.01, math.Abs(slx)))

		if cellSDF > 0.0 {
			// Dark Kapton substrate gap with gold interconnect tabs.
			foilNoise := tslrcPeriodicNoise(u, v, rep*16, seed^0x55aa)
			col = tslrcScaleRGB(kaptonDark, 0.85+0.30*foilNoise)
			h = 0.24 + 0.04*foilNoise
			rough = 0.54 + 0.12*foilNoise
			ao = 0.44

			// Gold interconnect tabs and stress-relief bridges in the gap.
			tabMask := math.Max(goldRibMask, goldBridgeMask*0.9)
			if tabMask > 0.01 {
				shimmer := 0.5 + 0.5*math.Sin((u*24.0+v*18.0)*math.Pi+foilNoise*2.0)
				gCol := tslrcLerpRGB(goldBase, goldBright, 0.35+0.45*shimmer)
				col = tslrcLerpRGB(col, gCol, tabMask)
				h = tslrcLerp(h, 0.54+0.05*shimmer, tabMask)
				rough = tslrcLerp(rough, 0.17+0.05*(1.0-shimmer), tabMask)
				ao = tslrcLerp(ao, 0.78, tabMask)
			}
		} else {
			// Multi-junction GaAs photovoltaic cell with angular polycrystalline Voronoi shimmer.
			inward := -cellSDF
			bevel := tslrcSmoothstep(0.0, 0.024, inward)

			// Polycrystalline grain angle & directional iridescent shift.
			grainLight := tslrcClamp01(0.5 + vor.tiltX*0.85 + vor.tiltY*0.65)
			grainBoundary := 1.0 - tslrcSmoothstep(0.0, 0.045, vor.edgeDist)

			base := tslrcLerpRGB(waferDark, waferViolet, 0.35+0.55*vor.cellHash)
			base = tslrcLerpRGB(base, waferCyan, grainLight*0.38)
			base = tslrcHueShiftRGB(base, (cellHash1-0.5)*0.07+vor.hueShift*0.09)
			// Subtle darkened crystal grain seam.
			base = tslrcScaleRGB(base, 1.0-0.16*grainBoundary)

			// Fine horizontal gold micro-grid collector lines (14 per sub-cell).
			fingerPhase := (sly + 0.5) * 14.0
			fingerFrac := math.Abs(fingerPhase - math.Floor(fingerPhase) - 0.5)
			fingerMask := (1.0 - tslrcSmoothstep(0.028, 0.065, fingerFrac)) * tslrcSmoothstep(0.01, 0.03, inward)

			col = base
			h = 0.48 + 0.14*bevel + (vor.cellHash-0.5)*0.025 - grainBoundary*0.015
			rough = 0.11 + 0.07*(1.0-grainLight) + 0.05*grainBoundary
			ao = 0.80 + 0.16*bevel - 0.06*grainBoundary
			tiltX = vor.tiltX * 0.24
			tiltY = vor.tiltY * 0.24

			if fingerMask > 0.001 {
				col = tslrcLerpRGB(col, goldBase, fingerMask*0.65)
				h += fingerMask * 0.025
				rough = tslrcLerp(rough, 0.22, fingerMask*0.6)
			}

			// Twin vertical gold foil busbars with subtle crimp shimmer.
			if goldRibMask > 0.001 {
				ribProfile := 1.0 - tslrcClamp01(goldEdgeDist/goldRibHalfW)
				crimp := 0.5 + 0.5*math.Sin((sly+0.5)*12.0*2.0*math.Pi)
				gCol := tslrcLerpRGB(goldShadow, goldBase, 0.45+0.55*ribProfile)
				gCol = tslrcLerpRGB(gCol, goldBright, (0.35+0.45*crimp)*ribProfile)
				col = tslrcLerpRGB(col, gCol, goldRibMask*0.96)
				h += goldRibMask * (0.09 + 0.025*crimp)
				rough = tslrcLerp(rough, 0.15+0.07*(1.0-ribProfile), goldRibMask)
				ao = tslrcLerp(ao, 0.94, goldRibMask*0.5)
				tiltX = tslrcLerp(tiltX, (cellHash2-0.5)*0.10, goldRibMask)
				tiltY = tslrcLerp(tiltY, (crimp-0.5)*0.12, goldRibMask)
			}

			col = tslrcScaleRGB(col, 0.80+0.20*bevel)
			_ = cellHash3
		}
	}

	// Space weathering: micrometeoroid micro-pits, thermal haze, and atomic-oxygen dulling.
	if cfg.Wear > 0.001 {
		wearPeriod := rep * 3
		if wearPeriod < 6 {
			wearPeriod = 6
		}
		haze := tslrcPeriodicFBM(u, v, wearPeriod, 3, seed^0x9b12)
		pits := tslrcPeriodicNoise(u, v, wearPeriod*4, seed^0xe421)
		pitMask := tslrcSmoothstep(0.91-cfg.Wear*0.09, 0.98-cfg.Wear*0.03, pits) * cfg.Wear
		hazeMask := tslrcClamp01(haze * cfg.Wear * 0.58)

		col = tslrcLerpRGB(col, tslrcRGB{0.62, 0.64, 0.68}, pitMask*0.55)
		col = tslrcLerpRGB(col, tslrcRGB{0.34, 0.36, 0.42}, hazeMask*0.24)
		rough = tslrcClamp01(rough + hazeMask*0.38 + pitMask*0.45)
		h -= pitMask * 0.09
		ao = tslrcClamp01(ao - pitMask*0.24 - hazeMask*0.08)
	}

	return tslrcSample{
		albedo: col,
		height: h,
		rough:  rough,
		ao:     ao,
		tiltX:  tiltX,
		tiltY:  tiltY,
	}
}

// tslrcEvalThinFilm synthesizes sleek stealth matte-black architectural CIGS solar
// shingle tiles with subtle laser-scribed hairline stripes, dark bronze framing seams,
// and satin anti-reflective coating.
func tslrcEvalThinFilm(u, v float64, cfg tslrcConfig, seed uint64) tslrcSample {
	cols := cfg.Repeat
	// Even row count guarantees 0.5-column running-bond shingle stagger wraps seamlessly.
	rows := cols * 2
	colF := float64(cols)
	rowF := float64(rows)

	gv := v * rowF
	ry := int(math.Floor(gv)) % rows
	ly := gv - math.Floor(gv) // [0, 1) from top to bottom of shingle

	stagger := 0.0
	if ry%2 == 1 {
		stagger = 0.5
	}
	gu := tslrcWrap01(u+stagger/colF) * colF
	rx := int(math.Floor(gu)) % cols
	lx := gu - math.Floor(gu) // [0, 1) across shingle width

	tileHash1 := tslrcHash2(uint64(rx), uint64(ry), seed^0x517cc1b7)
	tileHash2 := tslrcHash2(uint64(rx), uint64(ry), seed^0x94d049bb)
	tileHash3 := tslrcHash2(uint64(rx), uint64(ry), seed^0xbf58476d)

	// Dark bronze architectural framing seams & horizontal shingle overlap lip.
	const seamX = 0.022
	const seamY = 0.055
	distX := math.Min(lx, 1.0-lx)
	distY := math.Min(ly, 1.0-ly)

	inSeamX := distX < seamX
	inSeamY := distY < seamY

	// Subtle satin anti-reflective micro-texture.
	satinGrain := tslrcPeriodicFBM(u, v, cols*12, 2, seed^0x61c8)
	coatWave := tslrcPeriodicFBM(u, v, cols*3, 2, seed^0x23a9)

	// Stealth matte-black CIGS absorber + dark bronze framing seam palette.
	cigsBase := tslrcRGB{0.052, 0.058, 0.072}
	cigsSheen := tslrcRGB{0.095, 0.108, 0.132}
	scribeCol := tslrcRGB{0.155, 0.145, 0.135}
	bronzeDark := tslrcRGB{0.115, 0.092, 0.074}
	bronzeMid := tslrcRGB{0.225, 0.178, 0.138}
	if cfg.HasTint {
		cigsBase = tslrcTintPalette(cigsBase, cfg.TintRGB, 0.72)
		cigsSheen = tslrcTintPalette(cigsSheen, cfg.TintRGB, 0.72)
	}

	var col tslrcRGB
	var h, rough, ao, tiltX, tiltY float64

	if inSeamX || inSeamY {
		// Dark bronze anodized architectural framing trim & recessed expansion joint.
		seamDist := math.Min(distX/seamX, distY/seamY)
		jointGroove := 1.0 - tslrcSmoothstep(0.0, 0.34, seamDist)
		trimBevel := tslrcSmoothstep(0.28, 0.92, seamDist)

		col = tslrcLerpRGB(bronzeDark, bronzeMid, trimBevel*(0.65+0.35*satinGrain))
		col = tslrcScaleRGB(col, 1.0-0.55*jointGroove)
		h = 0.32 + 0.24*trimBevel - 0.18*jointGroove
		rough = 0.52 + 0.18*jointGroove + 0.08*satinGrain
		ao = 0.42 + 0.36*trimBevel - 0.22*jointGroove
	} else {
		// Sleek stealth matte-black CIGS solar shingle surface.
		inwardX := (distX - seamX) / (0.5 - seamX)
		inwardY := (distY - seamY) / (0.5 - seamY)
		edgeBevel := tslrcSmoothstep(0.0, 0.05, math.Min(inwardX, inwardY))

		// Subtle per-shingle tone and anti-reflective sheen variation.
		tone := 0.25 + 0.50*tileHash1 + 0.25*coatWave
		col = tslrcLerpRGB(cigsBase, cigsSheen, tone*0.65)
		col = tslrcHueShiftRGB(col, (tileHash2-0.5)*0.03)
		col = tslrcScaleRGB(col, 0.92+0.14*satinGrain)

		// Subtle P1/P2/P3 laser-scribed hairline vertical stripes (12 stripes per shingle).
		const scribesPerTile = 12.0
		scribePhase := lx * scribesPerTile
		scribeFrac := math.Abs(scribePhase - math.Floor(scribePhase) - 0.5)
		scribeMask := (1.0 - tslrcSmoothstep(0.018, 0.052, scribeFrac)) * edgeBevel

		// Shingle overlap ramp: bottom edge rises proudly over the row below, top edge sits under upper shingle shadow.
		shingleRamp := ly
		topLipShadow := 1.0 - tslrcSmoothstep(0.0, 0.16, ly-seamY)

		col = tslrcLerpRGB(col, scribeCol, scribeMask*0.58)
		col = tslrcScaleRGB(col, 1.0-0.28*topLipShadow)

		h = 0.54 + 0.18*shingleRamp + 0.08*edgeBevel - 0.025*scribeMask + (coatWave-0.5)*0.015
		rough = 0.29 + 0.08*satinGrain + (tileHash3-0.5)*0.04 + 0.06*scribeMask
		ao = (0.86+0.12*edgeBevel)*(1.0-0.26*topLipShadow) - 0.04*scribeMask
		tiltX = (tileHash2 - 0.5) * 0.04
		tiltY = 0.10 + (tileHash3-0.5)*0.04
	}

	// Architectural weathering: rain mineral streaks, soot along overlap lip, satin wear.
	if cfg.Wear > 0.001 {
		wearPeriod := cols * 2
		if wearPeriod < 4 {
			wearPeriod = 4
		}
		streak := tslrcPeriodicFBM(u*3.0, v*0.5, wearPeriod, 3, seed^0xd1e4)
		soot := tslrcPeriodicFBM(u, v, wearPeriod*2, 3, seed^0x84b2)
		lipProx := 1.0 - tslrcSmoothstep(0.0, 0.22, distY)

		dustMask := tslrcClamp01((lipProx*0.65 + soot*0.45) * cfg.Wear)
		streakMask := tslrcSmoothstep(0.58-cfg.Wear*0.18, 0.86-cfg.Wear*0.08, streak) * cfg.Wear

		col = tslrcLerpRGB(col, tslrcRGB{0.24, 0.22, 0.20}, dustMask*0.45)
		col = tslrcLerpRGB(col, tslrcRGB{0.20, 0.21, 0.23}, streakMask*0.28)
		rough = tslrcClamp01(rough + dustMask*0.36 + streakMask*0.24)
		ao = tslrcClamp01(ao - dustMask*0.16)
	}

	return tslrcSample{
		albedo: col,
		height: h,
		rough:  rough,
		ao:     ao,
		tiltX:  tiltX,
		tiltY:  tiltY,
	}
}

// tslrcTintPalette preserves the target luminance of base while shifting its chromaticity toward tint.
func tslrcTintPalette(base, tint tslrcRGB, strength float64) tslrcRGB {
	baseLuma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLuma := 0.2126*tint.r + 0.7152*tint.g + 0.0722*tint.b
	if tintLuma < 0.02 {
		tintLuma = 0.02
	}
	scale := (baseLuma + 0.03) / (tintLuma + 0.03)
	if scale > 2.2 {
		scale = 2.2
	}
	if scale < 0.25 {
		scale = 0.25
	}
	matched := tslrcRGB{
		r: tslrcClamp01(tint.r * scale),
		g: tslrcClamp01(tint.g * scale),
		b: tslrcClamp01(tint.b * scale),
	}
	return tslrcLerpRGB(base, matched, strength)
}

func tslrcPeriodicVoronoi(u, v float64, period int, seed uint64) tslrcVoronoiHit {
	if period < 1 {
		period = 1
	}
	pf := float64(period)
	px := tslrcWrap01(u) * pf
	py := tslrcWrap01(v) * pf
	ix := int(math.Floor(px)) % period
	iy := int(math.Floor(py)) % period

	bestD1 := 1e9
	bestD2 := 1e9
	bestCX, bestCY := 0, 0

	for dy := -1; dy <= 1; dy++ {
		ny := (iy + dy + period) % period
		for dx := -1; dx <= 1; dx++ {
			nx := (ix + dx + period) % period
			jx := 0.14 + 0.72*tslrcHash2(uint64(nx), uint64(ny), seed^0x13579bdf)
			jy := 0.14 + 0.72*tslrcHash2(uint64(nx), uint64(ny), seed^0x2468ace0)

			fx := float64(ix+dx) + jx
			fy := float64(iy+dy) + jy
			ddx := px - fx
			ddy := py - fy
			d := math.Hypot(ddx, ddy)
			if d < bestD1 {
				bestD2 = bestD1
				bestD1 = d
				bestCX = nx
				bestCY = ny
			} else if d < bestD2 {
				bestD2 = d
			}
		}
	}

	h1 := tslrcHash2(uint64(bestCX), uint64(bestCY), seed^0x9e3779b9)
	h2 := tslrcHash2(uint64(bestCX), uint64(bestCY), seed^0xbf58476d)
	h3 := tslrcHash2(uint64(bestCX), uint64(bestCY), seed^0x94d049bb)
	h4 := tslrcHash2(uint64(bestCX), uint64(bestCY), seed^0x31415926)

	return tslrcVoronoiHit{
		edgeDist: bestD2 - bestD1,
		cellHash: h1,
		tiltX:    (h2 - 0.5) * 2.0,
		tiltY:    (h3 - 0.5) * 2.0,
		hueShift: (h4 - 0.5) * 2.0,
	}
}

func tslrcPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 1.0
	period := basePeriod
	if period < 1 {
		period = 1
	}
	for i := 0; i < octaves; i++ {
		sum += amp * tslrcPeriodicNoise(u, v, period, seed+uint64(i)*0x9e3779b9)
		ampSum += amp
		amp *= 0.5
		period *= 2
	}
	return sum / ampSum
}

func tslrcPeriodicNoise(u, v float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	pf := float64(period)
	x := tslrcWrap01(u) * pf
	y := tslrcWrap01(v) * pf
	x0 := int(math.Floor(x)) % period
	y0 := int(math.Floor(y)) % period
	x1 := (x0 + 1) % period
	y1 := (y0 + 1) % period

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := tslrcHash2(uint64(x0), uint64(y0), seed)
	n10 := tslrcHash2(uint64(x1), uint64(y0), seed)
	n01 := tslrcHash2(uint64(x0), uint64(y1), seed)
	n11 := tslrcHash2(uint64(x1), uint64(y1), seed)

	nx0 := tslrcLerp(n00, n10, sx)
	nx1 := tslrcLerp(n01, n11, sx)
	return tslrcLerp(nx0, nx1, sy)
}

func tslrcHash1(x, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tslrcHash2(x, y, seed uint64) float64 {
	return tslrcHash1(x*0x9e3779b97f4a7c15^y*0x517cc1b727220a95, seed)
}

func tslrcHueShiftRGB(c tslrcRGB, shift float64) tslrcRGB {
	if math.Abs(shift) < 1e-6 {
		return c
	}
	angle := shift * 2.0 * math.Pi
	cosA := math.Cos(angle)
	sinA := math.Sin(angle)
	k := 1.0 / 3.0
	sqrtK := math.Sqrt(k)
	oneMinusC := 1.0 - cosA

	r := c.r*(cosA+oneMinusC*k) + c.g*(oneMinusC*k-sqrtK*sinA) + c.b*(oneMinusC*k+sqrtK*sinA)
	g := c.r*(oneMinusC*k+sqrtK*sinA) + c.g*(cosA+oneMinusC*k) + c.b*(oneMinusC*k-sqrtK*sinA)
	b := c.r*(oneMinusC*k-sqrtK*sinA) + c.g*(oneMinusC*k+sqrtK*sinA) + c.b*(cosA+oneMinusC*k)
	return tslrcRGB{
		r: tslrcClamp01(r),
		g: tslrcClamp01(g),
		b: tslrcClamp01(b),
	}
}

func tslrcSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		cL := img.NRGBAAt(0, y)
		cR := img.NRGBAAt(w-1, y)
		sum += tslrcRGBDiff(cL, cR)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += tslrcRGBDiff(cT, cB)
		count++
	}
	return sum / float64(count)
}

func tslrcGraySeamlessEdgeDiff(img *image.Gray) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		l := float64(img.GrayAt(0, y).Y) / 255.0
		r := float64(img.GrayAt(w-1, y).Y) / 255.0
		sum += math.Abs(l - r)
		count++
	}
	for x := 0; x < w; x++ {
		t := float64(img.GrayAt(x, 0).Y) / 255.0
		bt := float64(img.GrayAt(x, h-1).Y) / 255.0
		sum += math.Abs(t - bt)
		count++
	}
	return sum / float64(count)
}

func tslrcRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func tslrcWritePNG(path string, img image.Image) error {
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

func tslrcWrap01(v float64) float64 {
	v -= math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tslrcLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tslrcLerpRGB(a, b tslrcRGB, t float64) tslrcRGB {
	return tslrcRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tslrcScaleRGB(c tslrcRGB, s float64) tslrcRGB {
	return tslrcRGB{
		r: tslrcClamp01(c.r * s),
		g: tslrcClamp01(c.g * s),
		b: tslrcClamp01(c.b * s),
	}
}

func tslrcSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tslrcClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tslrcClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tslrcToByte(v float64) uint8 {
	v = tslrcClamp01(v)
	return uint8(math.Round(v * 255.0))
}
